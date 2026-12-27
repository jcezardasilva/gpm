// GPM frontend — plain ES module, talks to Go through the Wails runtime.
import { LAYOUTS, LAYOUT_ORDER, layoutForPlatform, renderPad, layoutButtons } from "./layouts.js";

const call = (method, ...args) => wails.Call.ByName(`main.GPMService.${method}`, ...args);
const $ = (id) => document.getElementById(id);

const LOGICAL = [
  "south", "east", "west", "north", "l1", "r1", "l2", "r2",
  "select", "start", "l3", "r3", "home",
  "dpad_up", "dpad_down", "dpad_left", "dpad_right",
];
const LOGICAL_NAMES = {
  south: "Face inferior", east: "Face direita", west: "Face esquerda", north: "Face superior",
  l1: "Ombro esquerdo", r1: "Ombro direito", l2: "Gatilho esquerdo", r2: "Gatilho direito",
  select: "Select / View", start: "Start / Menu", l3: "Analógico esq. (clique)", r3: "Analógico dir. (clique)",
  home: "Home / Guia", dpad_up: "Direcional ↑", dpad_down: "Direcional ↓",
  dpad_left: "Direcional ←", dpad_right: "Direcional →",
};
const XINPUT_DEFAULT = {
  "xi:a": "south", "xi:b": "east", "xi:x": "west", "xi:y": "north",
  "xi:lb": "l1", "xi:rb": "r1", "xi:back": "select", "xi:start": "start",
  "xi:ls": "l3", "xi:rs": "r3",
};
// Common DirectInput layout of DualShock 4 / DualSense over HID.
const PLAYSTATION_DEFAULT = {
  "btn:1": "west", "btn:2": "south", "btn:3": "east", "btn:4": "north",
  "btn:5": "l1", "btn:6": "r1", "btn:7": "l2", "btn:8": "r2",
  "btn:9": "select", "btn:10": "start", "btn:11": "l3", "btn:12": "r3", "btn:13": "home",
};
const BUS_LABEL = { usb: "USB", bluetooth: "Bluetooth", ble: "Bluetooth LE", unknown: "Desconhecido" };

const state = {
  devices: [],
  profiles: [],
  platforms: [],
  selectedId: null,   // controller open in the mapping panel; null = mosaic
  draft: null,        // profile being edited
  dirty: false,
  mappingLogical: null,
  live: new Map(),    // device id -> last tester state
  status: new Map(),  // device id -> { running, slot, error }
  arrange: localStorage.getItem("gpm.arrange") === "row" ? "row" : "grid",
};

// ---- helpers ----------------------------------------------------------------

const selected = () => state.devices.find((d) => d.id === state.selectedId);
const platformInfo = (id) => state.platforms.find((p) => p.id === id) || state.platforms.at(-1);
const displayName = (d) => d.profile?.alias || d.name;
const colorOf = (platform) => `var(--${platform || "generic"})`;
const layoutOf = (p) => (p.layout && LAYOUTS[p.layout] ? p.layout : layoutForPlatform(p.platform));

// The saved map, or the usual one for this kind of controller if there is none.
function mapOf(d, profile) {
  const map = profile.buttonMap;
  return map && Object.keys(map).length ? map : defaultMap(d);
}

function defaultMap(d) {
  if (d.api === "xinput") return { ...XINPUT_DEFAULT };
  if (d.platform === "playstation") return { ...PLAYSTATION_DEFAULT };
  return {};
}

function el(tag, props = {}, ...children) {
  const e = document.createElement(tag);
  Object.assign(e, props);
  for (const c of children) e.append(c);
  return e;
}

function toast(title, sub, off = false) {
  const t = el("div", { className: `toast${off ? " off" : ""}` }, el("b", { textContent: title }), el("span", { textContent: sub }));
  $("toasts").append(t);
  setTimeout(() => t.remove(), 4500);
}

// ---- rendering --------------------------------------------------------------

function renderLists() {
  const ul = $("connected");
  ul.replaceChildren();
  for (const d of state.devices) {
    const li = el("li", { className: d.id === state.selectedId ? "active" : "" },
      el("span", { className: "dot" }),
      el("div", {}, el("div", { className: "title", textContent: displayName(d) }),
        el("div", { className: "sub", textContent: platformInfo(d.profile.platform)?.name ?? "" })),
      el("span", { className: "bus", textContent: BUS_LABEL[d.bus] ?? d.bus }));
    li.querySelector(".dot").style.background = colorOf(d.profile.platform);
    li.onclick = () => showInMosaic(d.id);
    ul.append(li);
  }
  $("no-devices").hidden = state.devices.length > 0;

  const connectedKeys = new Set(state.devices.map((d) => d.key));
  const known = $("known");
  known.replaceChildren();
  for (const p of state.profiles.filter((p) => !connectedKeys.has(p.key))) {
    const seen = p.lastSeen ? new Date(p.lastSeen).toLocaleString("pt-BR") : "—";
    const li = el("li", {},
      el("span", { className: "dot" }),
      el("div", {}, el("div", { className: "title", textContent: p.alias || p.name || p.key }),
        el("div", { className: "sub", textContent: `visto em ${seen}` })),
      el("span"));
    li.querySelector(".dot").style.background = colorOf(p.platform);
    known.append(li);
  }
}

function render() {
  renderLists();
  renderMosaic();
  renderPanel();
}

// ---- mosaic -----------------------------------------------------------------

const tiles = new Map(); // device id -> { root, svg, pressed, error, slot }

function renderMosaic() {
  const open = !!selected();
  $("mosaic").hidden = open;
  $("placeholder").hidden = state.devices.length > 0;
  $("tiles").hidden = state.devices.length === 0;
  $("m-count").textContent = state.devices.length || "";
  for (const b of document.querySelectorAll("#arrange button")) {
    b.setAttribute("aria-pressed", String(b.dataset.arrange === state.arrange));
  }
  tiles.clear();
  if (open) return;
  $("tiles").replaceChildren(...state.devices.map(buildTile));
  arrangeTiles();
  state.devices.forEach((d) => { paintStatus(d.id); paintTile(d.id); });
}

function buildTile(d) {
  const p = d.profile;
  const plat = platformInfo(p.platform);
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "0 0 400 240");
  svg.setAttribute("class", "pad");
  svg.setAttribute("role", "img");
  svg.setAttribute("aria-label", `Estado de ${displayName(d)}`);
  renderPad(svg, layoutOf(p), plat.faces);

  const slot = d.api === "xinput" ? slotSelect(d.id) : null;
  const pressed = el("span", { className: "tile-pressed mono", textContent: "—" });
  const error = el("p", { className: "error", hidden: true });
  const map = el("button", { className: "btn small", textContent: "Mapear botões", onclick: () => openPanel(d.id) });
  const dot = el("span", { className: "dot" });
  dot.style.background = colorOf(p.platform);

  const root = el("article", { className: "tile" },
    el("header", {}, dot,
      el("div", { className: "tile-name" },
        el("h3", { textContent: displayName(d), title: displayName(d) }),
        el("div", { className: "sub", textContent: `${plat.name} · ${BUS_LABEL[d.bus] ?? d.bus}` })),
      ...(slot ? [slot] : [])),
    svg, error,
    el("footer", {}, pressed, map));
  tiles.set(d.id, { root, svg, pressed, error, slot });
  return root;
}

// Picks the number of columns that draws the controllers as large as possible.
const TILE = { gap: 14, minW: 250, rowMinW: 160, minH: 230, chromeW: 28, chromeH: 126 };
function arrangeTiles() {
  const box = $("tiles");
  const n = state.devices.length;
  if (!n || !box.clientWidth) return;
  let cols = n;
  if (state.arrange === "grid") {
    let best = -1;
    const maxCols = Math.max(1, Math.min(n, Math.floor((box.clientWidth + TILE.gap) / (TILE.minW + TILE.gap))));
    for (let c = 1; c <= maxCols; c++) {
      const rows = Math.ceil(n / c);
      const w = (box.clientWidth - TILE.gap * (c - 1)) / c;
      const h = Math.max(TILE.minH, (box.clientHeight - TILE.gap * (rows - 1)) / rows);
      const overflow = rows * (TILE.minH + TILE.gap) - TILE.gap > box.clientHeight;
      const scale = Math.min((w - TILE.chromeW) / 400, (h - TILE.chromeH) / 240) - (overflow ? 10 - c : 0);
      if (scale > best || c === 1) { best = scale; cols = c; }
    }
  }
  box.style.gridTemplateColumns = `repeat(${cols}, minmax(${state.arrange === "row" ? TILE.rowMinW : 0}px, 1fr))`;
  box.classList.toggle("row", state.arrange === "row");
}

function paintTile(id) {
  const t = tiles.get(id);
  const d = state.devices.find((x) => x.id === id);
  if (!t || !d) return;
  const st = state.live.get(id) ?? IDLE;
  const on = paintPad(t.svg, st, d.profile, mapOf(d, d.profile));
  const buttons = st.buttons ?? [];
  t.pressed.textContent = buttons.join(" ") || "—";
  t.root.classList.toggle("pressing", on.size > 0 || buttons.length > 0);
}

function flashTile(id) {
  const t = tiles.get(id);
  if (!t) return;
  t.root.scrollIntoView({ block: "nearest", inline: "nearest" });
  t.root.classList.remove("flash");
  void t.root.offsetWidth; // restart the animation
  t.root.classList.add("flash");
}

// ---- mapping panel ----------------------------------------------------------

function renderPanel() {
  const d = selected();
  $("panel").hidden = !d;
  if (!d) return;

  const p = state.draft;
  $("d-name").textContent = p.alias || d.name;
  const plat = platformInfo(p.platform);
  $("d-platform").textContent = plat.name;
  $("d-platform").style.background = colorOf(p.platform);
  $("d-bus").textContent = BUS_LABEL[d.bus] ?? d.bus;
  $("d-api").textContent = d.api === "xinput" ? "XInput" : "HID";
  $("d-ids").textContent = `${d.vid}:${d.pid}`;
  $("d-new").hidden = d.knownProfile;
  $("d-key").textContent = `Chave do perfil: ${d.key}${d.serial ? "" : " (sem serial: compartilhado por todos deste modelo)"}`;

  $("f-alias").value = p.alias ?? "";
  $("f-platform").value = p.platform;
  $("f-deadzone").value = p.deadzone;
  $("f-deadzone-out").textContent = `${Math.round(p.deadzone * 100)}%`;
  $("f-inverty").checked = !!p.invertY;
  $("save").disabled = !state.dirty;
  renderSteamButton();

  $("f-layout").value = p.layout && LAYOUTS[p.layout] ? p.layout : "";
  renderPadView();
  renderMapping();
  paintStatus(d.id);
}

function renderPadView() {
  const p = state.draft;
  renderPad($("pad"), layoutOf(p), platformInfo(p.platform).faces);
  paintPanel();
}

function renderLayoutOptions() {
  const auto = el("option", { value: "", textContent: "Layout: automático" });
  $("f-layout").replaceChildren(auto, ...LAYOUT_ORDER.map((id) => el("option", { value: id, textContent: `Layout: ${LAYOUTS[id].name}` })));
}

function renderMapping() {
  const plat = platformInfo(state.draft.platform);
  const map = state.draft.buttonMap;
  const reverse = Object.fromEntries(Object.entries(map).map(([phys, log]) => [log, phys]));
  const drawn = layoutButtons(layoutOf(state.draft));
  const tbody = $("map-rows");
  tbody.replaceChildren();
  for (const log of LOGICAL) {
    const btn = el("button", {
      className: `btn small${state.mappingLogical === log ? " active" : ""}`,
      textContent: state.mappingLogical === log ? "Aperte…" : "Mapear",
    });
    btn.onclick = () => {
      state.mappingLogical = state.mappingLogical === log ? null : log;
      state.captureHeld = new Set(state.live.get(state.selectedId)?.buttons ?? []);
      renderMapping();
    };
    const clear = el("button", { className: "btn small ghost", textContent: "✕", title: "Limpar", disabled: !reverse[log] });
    clear.onclick = () => { delete map[reverse[log]]; markDirty(); renderMapping(); };
    const tr = el("tr", {},
      el("td", {}, el("span", { className: "pill", textContent: plat.faces[log] ?? log }), " ", LOGICAL_NAMES[log]),
      el("td", { className: "mono", textContent: reverse[log] ?? "—" }),
      el("td", {}, btn, " ", clear));
    tr.dataset.logical = log;
    if (!drawn.has(log)) tr.classList.add("absent");
    tbody.append(tr);
  }
  for (const s of document.querySelectorAll("#pad [data-logical]")) {
    s.classList.toggle("mapping", s.dataset.logical === state.mappingLogical);
  }
}

// ---- tester -----------------------------------------------------------------

const HAT_DIRS = { 0: ["dpad_up"], 45: ["dpad_up", "dpad_right"], 90: ["dpad_right"], 135: ["dpad_down", "dpad_right"],
  180: ["dpad_down"], 225: ["dpad_down", "dpad_left"], 270: ["dpad_left"], 315: ["dpad_up", "dpad_left"] };
const HAT_TEXT = { "-1": "centro", 0: "↑", 45: "↗", 90: "→", 135: "↘", 180: "↓", 225: "↙", 270: "←", 315: "↖" };

function stickAxes(axes) {
  if ("LX" in axes) return { l: ["LX", "LY", true], r: ["RX", "RY", true], l2: "LT", r2: "RT" };
  const hasZRz = "Z" in axes && "Rz" in axes;
  return hasZRz
    ? { l: ["X", "Y", false], r: ["Z", "Rz", false], l2: "Rx", r2: "Ry" }
    : { l: ["X", "Y", false], r: ["Rx", "Ry", false], l2: "Z", r2: "Rz" };
}

function applyDeadzone(v, dz = 0) {
  if (Math.abs(v) < dz) return 0;
  return Math.sign(v) * (Math.abs(v) - dz) / (1 - dz);
}

const IDLE = { buttons: [], axes: {}, hat: -1 };

function onTesterState(st) {
  state.live.set(st.deviceId, st);
  if (state.mappingLogical && st.deviceId === state.selectedId) capture(new Set(st.buttons ?? []));
  schedulePaint(st.deviceId);
}

// Mapping capture: takes the first physical input pressed after clicking "Mapear".
function capture(pressed) {
  const map = state.draft.buttonMap;
  const fresh = [...pressed].find((b) => !state.captureHeld.has(b));
  state.captureHeld = pressed;
  if (!fresh) return;
  for (const [k, v] of Object.entries(map)) if (v === state.mappingLogical || k === fresh) delete map[k];
  map[fresh] = state.mappingLogical;
  state.mappingLogical = null;
  markDirty();
  renderMapping();
}

// Several controllers can send ~60 states per second each: paint once per frame.
const toPaint = new Set();
function schedulePaint(id) {
  if (!toPaint.size) requestAnimationFrame(() => {
    const ids = [...toPaint];
    toPaint.clear();
    for (const x of ids) {
      if (x === state.selectedId) paintPanel();
      else paintTile(x);
    }
  });
  toPaint.add(id);
}

/** Applies a tester state to a drawing; returns the logical buttons that are on. */
function paintPad(svg, st, profile, map) {
  const pressed = new Set(st.buttons ?? []);
  const axes = st.axes ?? {};
  const sa = stickAxes(axes);

  const logicalOn = new Set([...pressed].map((b) => map[b]).filter(Boolean));
  const hatDirs = HAT_DIRS[st.hat] ?? [];
  for (const l of hatDirs) logicalOn.add(l);
  // Analog triggers count as pressed past half travel (arcade layouts draw them as buttons).
  const trig = { l2: axes[sa.l2], r2: axes[sa.r2] };
  for (const [l, v] of Object.entries(trig)) if (v !== undefined && v > 0) logicalOn.add(l);

  for (const s of svg.querySelectorAll("[data-logical]")) s.classList.toggle("on", logicalOn.has(s.dataset.logical));

  for (const f of svg.querySelectorAll("[data-fill]")) {
    const v = trig[f.dataset.fill];
    f.setAttribute("width", v === undefined ? 0 : ((v + 1) / 2) * Number(f.dataset.w));
  }

  const invY = profile.invertY ? -1 : 1;
  const hatVec = { x: 0, y: 0 };
  if (hatDirs.includes("dpad_left")) hatVec.x = -1;
  if (hatDirs.includes("dpad_right")) hatVec.x = 1;
  if (hatDirs.includes("dpad_up")) hatVec.y = -1;
  if (hatDirs.includes("dpad_down")) hatVec.y = 1;
  for (const dot of svg.querySelectorAll("[data-stick]")) {
    const [ax, ay, yUp] = sa[dot.dataset.stick];
    let x = applyDeadzone(axes[ax] ?? 0, profile.deadzone);
    let y = applyDeadzone(axes[ay] ?? 0, profile.deadzone) * (yUp ? -1 : 1) * invY;
    if (dot.dataset.hat && (hatVec.x || hatVec.y)) {
      const n = Math.hypot(hatVec.x, hatVec.y);
      x = hatVec.x / n; y = hatVec.y / n;
    }
    const cx = Number(dot.dataset.cx) + x * Number(dot.dataset.travel);
    const cy = Number(dot.dataset.cy) + y * Number(dot.dataset.travel);
    dot.setAttribute("cx", cx);
    dot.setAttribute("cy", cy);
    const lever = svg.querySelector(`[data-lever="${dot.dataset.stick}"]`);
    if (lever) { lever.setAttribute("x2", cx); lever.setAttribute("y2", cy); }
  }

  return logicalOn;
}

function paintPanel() {
  if (!selected()) return;
  const st = state.live.get(state.selectedId) ?? IDLE;
  const axes = st.axes ?? {};
  const pressed = new Set(st.buttons ?? []);
  const logicalOn = paintPad($("pad"), st, state.draft, state.draft.buttonMap);
  for (const tr of $("map-rows").children) tr.classList.toggle("pressed", logicalOn.has(tr.dataset.logical));

  $("v-buttons").textContent = pressed.size ? [...pressed].join(" ") : "—";
  $("v-hat").textContent = HAT_TEXT[st.hat] ?? `${st.hat}°`;

  const box = $("v-axes");
  for (const name of Object.keys(axes).sort()) {
    let row = box.querySelector(`[data-axis="${name}"]`);
    if (!row) {
      row = el("div", { className: "axis" }, el("span", { className: "mono", textContent: name }),
        el("div", { className: "bar" }, el("i")), el("span", { className: "val mono" }));
      row.dataset.axis = name;
      box.append(row);
    }
    const v = axes[name];
    const bar = row.querySelector("i");
    bar.style.left = `${50 + Math.min(0, v) * 50}%`;
    bar.style.width = `${Math.abs(v) * 50}%`;
    row.querySelector(".val").textContent = v.toFixed(2);
  }
}

// ---- reading status and XInput slots ------------------------------------------

function onTesterStatus(list) {
  state.status = new Map((list ?? []).map((s) => [s.deviceId, s]));
  for (const id of [...state.live.keys()]) {
    if (!state.status.get(id)?.running) state.live.delete(id);
  }
  for (const d of state.devices) { paintStatus(d.id); schedulePaint(d.id); }
}

function paintStatus(id) {
  const st = state.status.get(id);
  const show = (error, slot) => {
    error.textContent = st?.error ?? "";
    error.hidden = !st?.error;
    if (slot) slot.value = String(st?.slot ?? -1);
  };
  const t = tiles.get(id);
  if (t) show(t.error, t.slot);
  if (id === state.selectedId) show($("tester-error"));
}

// Windows doesn't tell which slot is which controller, so the user can fix it.
function slotSelect(id) {
  const sel = el("select", { title: "Slot XInput deste controle. Se outro controle já usa o slot, os dois trocam." },
    el("option", { value: "-1", textContent: "Sem slot", disabled: true, hidden: true }),
    ...[0, 1, 2, 3].map((i) => el("option", { value: String(i), textContent: `Slot ${i + 1}` })));
  sel.onchange = async () => {
    try { await call("SetXInputSlot", id, Number(sel.value)); }
    catch (e) { toast("Não foi possível trocar o slot", e?.message ?? String(e), true); paintStatus(id); }
  };
  return sel;
}

// ---- actions ----------------------------------------------------------------

function markDirty() {
  state.dirty = true;
  $("save").disabled = false;
  renderSteamButton();
}

// ---- Steam ------------------------------------------------------------------

function renderSteamButton() {
  const d = selected();
  const b = $("steam-apply");
  if (!d) return;
  const reason = d.api === "xinput"
    ? "Controles XInput (Xbox) já são reconhecidos nativamente pela Steam"
    : state.dirty ? "Salve o perfil antes de sincronizar com a Steam" : "";
  b.disabled = !!reason;
  b.title = reason || "Sincronizar com a Steam: grava este mapa de botões na configuração de controles genéricos da Steam";
}

function showDialog(...children) {
  const dlg = $("steam-dialog");
  dlg.replaceChildren(...children);
  if (!dlg.open) dlg.showModal();
}

const closeDialog = () => $("steam-dialog").close();
const codeBlock = (text) => el("div", { className: "code mono", textContent: text });

async function openSteamDialog() {
  const d = selected();
  if (!d) return;
  let pv;
  try {
    pv = await call("SteamPreview", d.id);
  } catch (e) {
    toast("Não é possível sincronizar com a Steam", e?.message ?? String(e), true);
    return;
  }
  if (!pv.status.found) {
    toast("Steam não encontrada", pv.status.error ?? "", true);
    return;
  }
  const apply = el("button", { className: "btn primary", textContent: "Sincronizar" });
  const parts = [
    el("h3", { textContent: `Sincronizar "${displayName(d)}" com a Steam` }),
    el("p", { textContent: "O GPM vai gravar o mapa de botões salvo deste controle na configuração de controles genéricos da Steam (config.vdf). Uma cópia de segurança do arquivo é feita antes." }),
    el("p", { className: "muted", textContent: "Mapeamento gerado:" }),
    codeBlock(pv.line),
  ];
  if (pv.current) parts.push(el("p", { className: "muted", textContent: "Mapeamento atual na Steam (será substituído):" }), codeBlock(pv.current));
  if (pv.warnings?.length) parts.push(el("ul", { className: "warn" }, ...pv.warnings.map((w) => el("li", { textContent: w }))));
  parts.push(el("p", { className: "hint mono", textContent: pv.status.dir }));
  parts.push(el("div", { className: "actions" },
    el("button", { className: "btn ghost", textContent: "Cancelar", onclick: closeDialog }), apply));
  apply.onclick = () => applySteam(d, apply);
  showDialog(...parts);
}

async function applySteam(d, button) {
  button.disabled = true;
  let res;
  try {
    res = await call("ApplyToSteam", d.id);
  } catch (e) {
    button.disabled = false;
    toast("Erro ao sincronizar com a Steam", e?.message ?? String(e), true);
    return;
  }
  // Steam only reads its controller mappings at startup.
  const how = res.steamRunning
    ? "Feche a Steam pelo menu Steam → Sair (fechar a janela apenas a minimiza para a bandeja) e abra-a de novo. Assim que ela fechar, o GPM grava o mapeamento outra vez, para que a Steam não o sobrescreva ao sair."
    : "A Steam está fechada: o novo mapeamento será carregado quando você abri-la.";
  const ok = el("button", { className: "btn primary", textContent: "Entendi", onclick: closeDialog });
  showDialog(
    el("h3", { textContent: "Mapeamento sincronizado" }),
    el("div", { className: "notice" },
      el("b", { textContent: "Reinicie a Steam para atualizar o mapeamento." }),
      el("p", { textContent: how })),
    ...(res.warnings?.length ? [el("ul", { className: "warn" }, ...res.warnings.map((w) => el("li", { textContent: w })))] : []),
    el("p", { className: "hint", textContent: "No jogo, deixe o Steam Input ativado (Propriedades → Controle) e, nas configurações de Controle da Steam, ative o suporte a controles genéricos." }),
    el("div", { className: "actions" }, ok),
  );
  ok.focus();
}

function loadDraft(d) {
  state.draft = structuredClone(d.profile);
  state.draft.buttonMap = { ...mapOf(d, d.profile) };
  state.dirty = false;
}

function openPanel(id) {
  state.selectedId = id;
  state.mappingLogical = null;
  loadDraft(selected());
  $("v-axes").replaceChildren();
  render();
  $("detail").scrollTop = 0;
}

/** Returns to the mosaic; false if the user chose to keep editing. */
function closePanel() {
  if (!state.selectedId) return true;
  if (state.dirty && !confirm("Descartar alterações não salvas?")) return false;
  state.selectedId = null;
  state.mappingLogical = null;
  state.dirty = false;
  render();
  return true;
}

function showInMosaic(id) {
  if (closePanel()) flashTile(id);
}

async function save() {
  try {
    await call("SaveProfile", state.draft);
    state.dirty = false;
    await reload();
    toast("Perfil salvo", displayName(selected() ?? { name: state.draft.name, profile: state.draft }));
  } catch (e) {
    toast("Erro ao salvar", e?.message ?? String(e), true);
  }
}

async function reload(devices) {
  state.devices = devices ?? (await call("ListDevices")) ?? [];
  state.profiles = (await call("ListProfiles")) ?? [];
  for (const id of [...state.live.keys()]) {
    if (!state.devices.some((d) => d.id === id)) state.live.delete(id);
  }
  const d = selected();
  if (!d) {
    state.selectedId = null;
    state.mappingLogical = null;
    state.dirty = false;
  } else if (!state.dirty) {
    loadDraft(d);
  }
  render();
}

// ---- wiring -----------------------------------------------------------------

// Backend events are handled one at a time so a device list refresh can't
// race with "focus this device" and leave the wrong controller selected.
let eventChain = Promise.resolve();
const serial = (fn) => (e) => {
  eventChain = eventChain.then(() => fn(e)).catch((err) => console.error(err));
};

function bindForm() {
  $("f-alias").oninput = (e) => { state.draft.alias = e.target.value.trim(); markDirty(); $("d-name").textContent = state.draft.alias || selected().name; };
  $("f-platform").onchange = (e) => { state.draft.platform = e.target.value; markDirty(); renderPanel(); };
  $("f-layout").onchange = (e) => { state.draft.layout = e.target.value; markDirty(); renderPadView(); renderMapping(); };
  $("f-deadzone").oninput = (e) => {
    state.draft.deadzone = Number(e.target.value);
    $("f-deadzone-out").textContent = `${Math.round(state.draft.deadzone * 100)}%`;
    markDirty();
    paintPanel();
  };
  $("f-inverty").onchange = (e) => { state.draft.invertY = e.target.checked; markDirty(); paintPanel(); };
  $("back").onclick = closePanel;
  for (const b of document.querySelectorAll("#arrange button")) b.onclick = () => {
    state.arrange = b.dataset.arrange;
    localStorage.setItem("gpm.arrange", state.arrange);
    renderMosaic();
  };
  new ResizeObserver(arrangeTiles).observe($("tiles"));
  $("save").onclick = save;
  $("steam-apply").onclick = openSteamDialog;
  $("forget").onclick = async () => {
    const d = selected();
    if (!d || !confirm(`Esquecer o perfil de "${displayName(d)}"?`)) return;
    await call("ForgetProfile", d.key);
    state.dirty = false;
    state.selectedId = null;
    await reload();
  };
  $("map-reset").onclick = () => { state.draft.buttonMap = defaultMap(selected()); markDirty(); renderMapping(); };
  $("rescan").onclick = async () => reload(await call("Rescan"));
  $("opt-popup").onchange = (e) => call("SetPopupOnChange", e.target.checked);
  $("opt-autostart").onchange = async (e) => {
    try { await call("SetAutostart", e.target.checked); }
    catch (err) { e.target.checked = !e.target.checked; toast("Não foi possível alterar", err?.message ?? String(err), true); }
  };
}

async function init() {
  state.platforms = await call("Platforms");
  $("f-platform").replaceChildren(...state.platforms.map((p) => el("option", { value: p.id, textContent: p.name })));
  renderLayoutOptions();
  const settings = await call("GetSettings");
  $("opt-popup").checked = settings.popupOnChange;
  $("opt-autostart").checked = settings.autostart;
  bindForm();

  wails.Events.On("devices:changed", serial((e) => reload(e.data)));
  wails.Events.On("device:connected", (e) => toast("Controle conectado", `${displayName(e.data)} · ${BUS_LABEL[e.data.bus] ?? ""}`));
  wails.Events.On("device:disconnected", (e) => toast("Controle desconectado", displayName(e.data), true));
  // A controller was just connected: point it out, unless one is being mapped.
  wails.Events.On("ui:focus-device", serial(async (e) => {
    if (!state.devices.some((d) => d.id === e.data)) await reload();
    if (!state.selectedId) flashTile(e.data);
  }));
  wails.Events.On("tester:state", (e) => onTesterState(e.data));
  wails.Events.On("tester:status", (e) => onTesterStatus(e.data));
  wails.Events.On("steam:applied", () => toast("Steam fechada", "Mapeamento gravado de novo. Pode abrir a Steam."));
  wails.Events.On("steam:error", (e) => toast("Erro ao regravar na Steam", e.data, true));
  wails.Events.On("settings:changed", (e) => { $("opt-autostart").checked = e.data.autostart; });

  await reload();
  onTesterStatus(await call("TesterStatus"));
}

init().catch((e) => console.error("init", e));
