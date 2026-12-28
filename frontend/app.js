// GPM frontend — plain ES module, talks to Go through the Wails runtime.
import { LAYOUTS, LAYOUT_ORDER, renderPad, layoutButtons } from "./layouts.js";
import { call, colorOf, defaultMap, displayName, el, IDLE, layoutOf, mapOf, padSvg, paintPad, platformOf, showPadColors, tintPad } from "./shared.js";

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
const BUS_LABEL = { usb: "USB", bluetooth: "Bluetooth", ble: "Bluetooth LE", unknown: "Desconhecido" };

const state = {
  devices: [],
  profiles: [],
  platforms: [],
  selectedId: null,   // controller open in the mapping panel; null = mosaic
  help: false,        // help open in place of the mosaic
  draft: null,        // profile being edited
  dirty: false,
  mappingLogical: null,
  live: new Map(),    // device id -> last tester state
  power: new Map(),   // device id -> battery, idle time
  status: new Map(),  // device id -> { running, slot, error }
  arrange: localStorage.getItem("gpm.arrange") === "row" ? "row" : "grid",
  // Where the remembered controllers that are not connected appear.
  offline: localStorage.getItem("gpm.offline") === "menu" ? "menu" : "mosaic",
  noSidebar: localStorage.getItem("gpm.noSidebar") === "1",
  customTitleBar: false,
};

// ---- helpers ----------------------------------------------------------------

const selected = () => state.devices.find((d) => d.id === state.selectedId);
const platformInfo = (id) => platformOf(state.platforms, id);
function toast(title, sub, off = false) {
  const t = el("div", { className: `toast${off ? " off" : ""}` }, el("b", { textContent: title }), el("span", { textContent: sub }));
  const box = $("toasts");
  box.append(t);
  // Showing it again puts it above a dialog opened in the meantime.
  if (box.matches(":popover-open")) box.hidePopover();
  box.showPopover();
  setTimeout(() => t.remove(), 4500);
}

// ---- rendering --------------------------------------------------------------

function offlineProfiles() {
  const connected = new Set(state.devices.map((d) => d.key));
  return state.profiles.filter((p) => !connected.has(p.key));
}

const offlineInMenu = () => state.offline === "menu" && !state.noSidebar;

// Imported profiles have Go's zero date until a controller uses them.
const seenText = (p) => (p.lastSeen && !p.lastSeen.startsWith("0001")
  ? `visto em ${new Date(p.lastSeen).toLocaleString("pt-BR", { dateStyle: "short", timeStyle: "short" })}` : "importado");

function renderLists() {
  const ul = $("connected");
  ul.replaceChildren();
  for (const d of state.devices) {
    const li = el("li", { className: d.id === state.selectedId ? "active" : "" },
      el("span", { className: "dot" }),
      el("div", {}, el("div", { className: "title", textContent: displayName(d) }),
        el("div", { className: "sub", textContent: platformInfo(d.profile.platform)?.name ?? "" })),
      el("span", { className: "bus", textContent: BUS_LABEL[d.bus] ?? d.bus }));
    li.querySelector(".dot").style.background = colorOf(d.profile);
    li.onclick = () => showInMosaic(d.id);
    ul.append(li);
  }
  $("no-devices").hidden = state.devices.length > 0;

  const known = $("known");
  known.replaceChildren();
  const offline = offlineInMenu() ? offlineProfiles() : [];
  $("known-section").hidden = !offline.length;
  for (const p of offline) {
    const li = el("li", {},
      el("span", { className: "dot" }),
      el("div", {}, el("div", { className: "title", textContent: p.alias || p.name || p.key }),
        el("div", { className: "sub", textContent: seenText(p) })),
      el("span"));
    li.querySelector(".dot").style.background = colorOf(p);
    known.append(li);
  }
}

function render() {
  renderLists();
  renderMosaic();
  renderPanel();
  renderHelp();
}

// ---- mosaic -----------------------------------------------------------------

const tiles = new Map(); // device id -> { root, svg, pressed, error, slot }

function renderMosaic() {
  const open = !!selected() || state.help;
  $("mosaic").hidden = open;
  const offline = !offlineInMenu() ? offlineProfiles() : [];
  const connected = state.devices.length;
  const total = connected + offline.length;
  $("placeholder").hidden = total > 0;
  $("tiles").hidden = total === 0;
  $("m-not-found").hidden = !state.noSidebar || connected > 0 || total === 0; // otherwise it is elsewhere
  $("m-count").textContent = [connected && `${connected} conectado${connected > 1 ? "s" : ""}`,
    offline.length && `${offline.length} desconectado${offline.length > 1 ? "s" : ""}`].filter(Boolean).join(" · ");
  for (const b of document.querySelectorAll("#arrange button")) {
    b.setAttribute("aria-pressed", String(b.dataset.arrange === state.arrange));
  }
  tiles.clear();
  if (open) return;
  $("tiles").replaceChildren(...state.devices.map(buildTile), ...offline.map(buildOfflineTile));
  arrangeTiles();
  state.devices.forEach((d) => { paintStatus(d.id); paintTile(d.id); paintPower(d.id); });
}

function buildTile(d) {
  const p = d.profile;
  const plat = platformInfo(p.platform);
  const svg = padSvg(d, state.platforms);

  const slot = d.api === "xinput" ? slotSelect(d.id) : null;
  const pressed = el("span", { className: "tile-pressed mono", textContent: "—" });
  const error = el("p", { className: "error", hidden: true });
  const power = el("div", { className: "sub", hidden: true });
  const map = el("button", { className: "btn small", textContent: "Configurar", onclick: () => openPanel(d.id) });
  const dot = el("span", { className: "dot" });
  dot.style.background = colorOf(p);

  const root = el("article", { className: "tile" },
    el("header", {}, dot,
      el("div", { className: "tile-name" },
        el("h3", { textContent: displayName(d), title: displayName(d) }),
        el("div", { className: "sub", textContent: `${plat.name} · ${BUS_LABEL[d.bus] ?? d.bus}` }), power),
      ...(slot ? [slot] : [])),
    svg, error,
    el("footer", {}, pressed, map));
  tiles.set(d.id, { root, svg, pressed, error, slot, power });
  return root;
}

// A remembered controller that is not connected: nothing to read or test.
function buildOfflineTile(p) {
  const d = { name: p.name || p.key, profile: p };
  const svg = padSvg(d, state.platforms);
  paintPad(svg, IDLE, p, {});
  const dot = el("span", { className: "dot" });
  dot.style.background = colorOf(p);
  return el("article", { className: "tile offline" },
    el("header", {}, dot,
      el("div", { className: "tile-name" },
        el("h3", { textContent: displayName(d), title: displayName(d) }),
        el("div", { className: "sub", textContent: `${platformInfo(p.platform).name} · ${seenText(p)}` }))),
    svg,
    el("footer", {}, el("span", { className: "tile-pressed", textContent: "Desconectado" })));
}

// Picks the number of columns that draws the controllers as large as possible.
const TILE = { gap: 14, minW: 250, rowMinW: 160, minH: 230, chromeW: 28, chromeH: 144 };
function arrangeTiles() {
  const box = $("tiles");
  const n = box.childElementCount;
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
  $("d-platform").style.background = colorOf(p);
  $("d-bus").textContent = BUS_LABEL[d.bus] ?? d.bus;
  $("d-api").textContent = d.api === "xinput" ? "XInput" : "HID";
  $("d-ids").textContent = `${d.vid}:${d.pid}`;
  $("d-new").hidden = d.knownProfile;
  $("d-key").textContent = `Chave do perfil: ${d.key}${d.serial ? "" : " (sem serial: compartilhado por todos deste modelo)"}`;

  $("f-alias").value = p.alias ?? "";
  $("f-platform").value = p.platform;
  renderColor();
  $("f-deadzone").value = p.deadzone;
  $("f-deadzone-out").textContent = `${Math.round(p.deadzone * 100)}%`;
  $("f-inverty").checked = !!p.invertY;
  $("save").disabled = !state.dirty;
  renderSteamButton();

  $("f-layout").value = p.layout && LAYOUTS[p.layout] ? p.layout : "";
  renderPadView();
  renderMapping();
  paintStatus(d.id);
  paintPower(d.id);
}

const SWATCHES = ["#ff5a5a", "#ff9f43", "#ffd93b", "#3ecf5a", "#2ed3c6", "#4f9dff", "#a06bff", "#ff6bcb"];

function renderColor() {
  const color = state.draft.color ?? "";
  const swatch = (c, label) => {
    const b = el("button", { type: "button", className: "swatch", title: label, ariaLabel: label, ariaPressed: String(c === color) });
    b.style.background = c || colorOf({ platform: state.draft.platform });
    if (!c) b.textContent = "A";
    b.onclick = () => setColor(c);
    return b;
  };
  $("f-swatches").replaceChildren(swatch("", "Automática (cor da plataforma)"), ...SWATCHES.map((c) => swatch(c, c)));
  $("f-color").value = color || getComputedStyle(document.documentElement).getPropertyValue(`--${state.draft.platform || "generic"}`).trim();
  $("f-color").classList.toggle("chosen", !!color && !SWATCHES.includes(color));
}

function setColor(color) {
  state.draft.color = color;
  markDirty();
  renderColor();
  tintPad($("pad"), state.draft);
  $("d-platform").style.background = colorOf(state.draft);
}

function renderPadView() {
  const p = state.draft;
  renderPad($("pad"), layoutOf(p), platformInfo(p.platform).faces);
  tintPad($("pad"), p);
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

const HAT_TEXT = { "-1": "centro", 0: "↑", 45: "↗", 90: "→", 135: "↘", 180: "↓", 225: "↙", 270: "←", 315: "↖" };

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

// ---- battery, idle time and vibration -----------------------------------------

const LEVEL_TEXT = { empty: "vazia", low: "baixa", medium: "média", full: "cheia" };

function batteryText(b) {
  if (!b.known) return "";
  if (b.wired) return "ligado por cabo";
  const text = b.percent !== undefined ? `${b.percent}%` : LEVEL_TEXT[b.level];
  return b.charging ? `${text}, carregando` : text;
}

function durationText(s) {
  if (s < 60) return `${s} s`;
  const m = Math.floor(s / 60);
  return m < 60 ? `${m} min` : `${Math.floor(m / 60)} h ${m % 60} min`;
}

const idleText = (p) => `${p.idleExact ? "" : "pelo menos "}${durationText(p.idleSeconds)}`;

function offText(p) {
  if (p.battery.wired) return "não, enquanto estiver no cabo";
  return p.autoOffMinutes ? `após cerca de ${p.autoOffMinutes} min sem uso (valor usual do modelo)` : "o controle não informa";
}

function paintPower(id) {
  const p = state.power.get(id);
  const t = tiles.get(id);
  if (t) {
    const parts = [];
    if (p?.battery.known) parts.push(p.battery.wired ? "No cabo" : `Bateria ${batteryText(p.battery)}`);
    if (p?.idleSeconds >= 60) parts.push(`sem uso há ${idleText(p)}`);
    t.power.textContent = parts.join(" · ");
    t.power.hidden = !parts.length;
    t.power.classList.toggle("power-low", ["empty", "low"].includes(p?.battery.level) && !p.battery.charging);
  }
  if (id !== state.selectedId) return;
  const d = selected();
  $("p-battery").textContent = p ? batteryText(p.battery) || "não informada" : "—";
  $("p-idle").textContent = p?.idleSeconds !== undefined ? idleText(p) : "—";
  $("p-off").textContent = p ? offText(p) : "—";
  $("vibration").hidden = !p?.canVibrate;
  $("vib-note").textContent = !p ? "" : !p.canVibrate ? "O GPM ainda não sabe fazer este modelo vibrar."
    : d.api === "hid" && d.bus === "bluetooth" ? "Por Bluetooth, o teste muda o modo do controle. Se um jogo antigo parar de lê-lo, desligue e ligue o controle." : "";
}

let askingPower = false;
async function refreshPower() {
  if (askingPower || !state.devices.length) return;
  askingPower = true;
  try {
    state.power = new Map((await call("PowerStatus")).map((p) => [p.deviceId, p]));
    for (const d of state.devices) paintPower(d.id);
  } catch (e) { console.error("power", e); }
  finally { askingPower = false; }
}

const VIBRATION_MS = 1500;
async function vibrate(strong, weak) {
  const id = state.selectedId;
  const power = Number($("vib-power").value);
  try { await call("Vibrate", id, strong * power, weak * power, VIBRATION_MS); }
  catch (e) { toast("Não foi possível vibrar", e?.message ?? String(e), true); }
}

// ---- updates ------------------------------------------------------------------

let announced = ""; // version already pointed out in this session

function showUpdate(v) {
  const busy = ["checking", "downloading", "restarting"].includes(v.state);
  $("up-version").textContent = v.supported || v.store ? `Versão ${v.version}` : "Versão de desenvolvimento";
  $("up-check").disabled = busy || !v.supported;
  $("up-check").hidden = $("up-auto").hidden = v.store;
  $("up-status").textContent = {
    checking: "Procurando…",
    current: "Você já tem a versão mais recente.",
    available: `A versão ${v.latest} está disponível.`,
    downloading: `Baixando a versão ${v.latest}: ${v.percent}%`,
    restarting: "Reiniciando o GPM…",
    error: v.error,
  }[v.state] ?? (v.supported ? "" : v.store ? "A Microsoft Store atualiza o GPM." : "As atualizações só funcionam nas versões publicadas.");
  $("up-status").hidden = !$("up-status").textContent;
  $("up-status").classList.toggle("failed", v.state === "error");
  $("up-new").hidden = !v.latest || busy;
  // Release notes are Markdown; as plain text they only need fewer marks.
  $("up-notes").textContent = (v.notes ?? "").replace(/^#+ /gm, "").replace(/\*\*|`/g, "").trim();
  $("up-notes").hidden = !v.notes;
  $("up-progress").hidden = v.state !== "downloading";
  $("up-progress").value = v.percent;
  $("opt-update").checked = v.auto;
  $("opt-update").disabled = !v.supported;
  const prefs = $("open-prefs");
  prefs.classList.toggle("has-update", !!v.latest);
  prefs.title = v.latest ? `Versão ${v.latest} disponível` : "";
  if (v.latest && announced !== v.latest) {
    announced = v.latest;
    if (!$("prefs").open) toast("Atualização disponível", `Versão ${v.latest}. Veja em Preferências.`);
  }
}

function openUpdates() {
  if (!document.querySelector("dialog:modal")) $("prefs").showModal();
  if ($("prefs").open) $("updates").scrollIntoView({ block: "center" });
}

async function bindUpdates() {
  wails.Events.On("update:changed", (e) => showUpdate(e.data));
  wails.Events.On("ui:show-updates", openUpdates);
  $("up-check").onclick = async () => showUpdate(await call("CheckForUpdate"));
  $("up-install").onclick = async () => {
    try { await call("InstallUpdate"); }
    catch (e) { toast("Não foi possível atualizar", e?.message ?? String(e), true); }
  };
  $("opt-update").onchange = async (e) => {
    try { await call("SetAutoUpdate", e.target.checked); }
    catch (err) { e.target.checked = !e.target.checked; toast("Não foi possível alterar", err?.message ?? String(err), true); }
  };
  const v = await call("GetUpdate");
  showUpdate(v);
  if (v.updatedFrom === v.version) toast("O GPM não foi atualizado", `Continua na versão ${v.version}. Tente de novo.`, true);
  else if (v.updatedFrom) toast("GPM atualizado", `Da versão ${v.updatedFrom} para a ${v.version}.`);
}

// ---- window layout ------------------------------------------------------------

// The top bar exists when it has something to replace: the title bar of
// Windows, the sidebar or both. The buttons move between it and the sidebar.
function layout() {
  const { noSidebar, customTitleBar } = state;
  const bar = noSidebar || customTitleBar;
  document.body.classList.toggle("no-sidebar", noSidebar);
  document.body.classList.toggle("custom-titlebar", customTitleBar);
  document.body.classList.toggle("topbar", bar);
  $("topbar").hidden = !bar;
  $("win-controls").hidden = !customTitleBar;
  const buttons = ["rescan", "import", "open-help", "open-prefs"].map($);
  if (noSidebar) $("topbar-actions").append(...buttons);
  else {
    const [rescanBtn, importBtn, help, prefs] = buttons;
    $("rescan-home").append(rescanBtn);
    $("actions-home").append(importBtn, help);
    $("actions-home").before(prefs);
  }
  $("opt-sidebar").checked = noSidebar;
  $("opt-titlebar").checked = customTitleBar;
  $("offline-hint").hidden = !noSidebar;
  for (const b of document.querySelectorAll("#offline-place button")) {
    b.disabled = noSidebar;
    b.setAttribute("aria-pressed", String((b.dataset.offline === "menu") === offlineInMenu()));
  }
}

async function paintMaximised() {
  if (!state.customTitleBar) return;
  const on = await wails.Window.IsMaximised();
  const b = $("win-max");
  b.title = on ? "Restaurar" : "Maximizar";
  b.setAttribute("aria-label", b.title);
  b.querySelector("path").setAttribute("d", on ? "M.5 2.5h7v7h-7zM2.5 2.5v-2h7v7h-2" : "M.5 .5h9v9h-9z");
}

function bindWindowControls() {
  $("win-min").onclick = () => wails.Window.Minimise();
  $("win-max").onclick = () => wails.Window.ToggleMaximise();
  $("win-close").onclick = () => wails.Window.Close();
  $("topbar").ondblclick = (e) => { // as in the title bar of Windows
    if (state.customTitleBar && !e.target.closest("button")) wails.Window.ToggleMaximise();
  };
  window.addEventListener("resize", paintMaximised);
  // An open dialog makes the rest of the page inert, but not these buttons.
  window.addEventListener("click", (e) => {
    if (!e.isTrusted || !state.customTitleBar || !document.querySelector("dialog:modal")) return;
    for (const b of $("win-controls").children) {
      const r = b.getBoundingClientRect();
      if (e.clientX >= r.left && e.clientX < r.right && e.clientY >= r.top && e.clientY < r.bottom) {
        e.stopPropagation();
        b.onclick();
        return;
      }
    }
  }, true);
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

// ---- sharing ----------------------------------------------------------------

async function copyText(text, what) {
  try {
    await wails.Clipboard.SetText(text);
    toast("Copiado", what);
  } catch (e) { toast("Não foi possível copiar", e?.message ?? String(e), true); }
}

// Shares what is on screen, saved or not, including the default button map.
async function openShareDialog() {
  const d = selected();
  if (!d) return;
  const profile = structuredClone(state.draft);
  let v;
  try { v = await call("ShareProfile", profile); }
  catch (e) { toast("Não foi possível compartilhar", e?.message ?? String(e), true); return; }

  const file = el("button", { className: "btn", textContent: "Salvar arquivo…" });
  file.onclick = async () => {
    try {
      const path = await call("ExportProfile", profile);
      if (path) toast("Perfil exportado", path);
    } catch (e) { toast("Erro ao exportar", e?.message ?? String(e), true); }
  };
  showDialog(
    el("h3", { textContent: `Compartilhar "${profile.alias || profile.name}"` }),
    el("div", { className: "share" },
      v.qr ? el("img", { src: v.qr, alt: "QR code com o link do perfil" })
        : el("p", { className: "muted", textContent: "Este perfil é grande demais para um QR code. Use o link ou o arquivo." }),
      el("div", { className: "share-actions" },
        el("p", { textContent: "Aponte a câmera do celular para o QR code e mande o link para o outro computador. Ou use uma destas opções:" }),
        el("button", { className: "btn", textContent: "Copiar link", onclick: () => copyText(v.link, "Link do perfil") }),
        el("button", { className: "btn", textContent: "Copiar código", onclick: () => copyText(v.code, "Código do perfil") }),
        file)),
    el("p", { className: "hint", textContent: "Vão o apelido, a aparência, o mapa de botões e os ajustes. O número de série não vai. O perfil fica dentro do próprio link: nada é guardado na internet." }),
    el("div", { className: "actions" }, el("button", { className: "btn primary", textContent: "Fechar", onclick: closeDialog })));
}

function openImportDialog() {
  const text = el("textarea", { className: "mono", placeholder: "Cole aqui o link ou o código do perfil", spellcheck: false, ariaLabel: "Link ou código do perfil" });
  const error = el("p", { className: "error", hidden: true });
  const next = el("button", { className: "btn primary", textContent: "Continuar" });
  const picker = el("input", { type: "file", accept: ".json", hidden: true });
  const read = async (data) => {
    error.hidden = true;
    try { chooseTarget(data, await call("ReadShared", data)); }
    catch (e) { error.textContent = e?.message ?? String(e); error.hidden = false; }
  };
  next.onclick = () => read(text.value);
  picker.onchange = async () => {
    const f = picker.files[0];
    picker.value = ""; // so the same file can be picked again
    if (!f) return;
    if (f.size > 65536) { error.textContent = "isto não é um perfil do GPM"; error.hidden = false; return; }
    read(await f.text());
  };
  showDialog(
    el("h3", { textContent: "Importar perfil" }), text, error, picker,
    el("div", { className: "actions" },
      el("button", { className: "btn", textContent: "Escolher arquivo…", onclick: () => picker.click() }),
      el("button", { className: "btn ghost", textContent: "Cancelar", onclick: closeDialog }), next));
  text.focus();
}

// Second step: shows what was received and asks which controller gets it.
function chooseTarget(data, p) {
  const model = `${p.vid}:${p.pid}`;
  const same = (x) => `${x.vid}:${x.pid}` === model;
  const targets = new Map(); // key -> { label, same }
  const byModel = (list) => [...list.filter(same), ...list.filter((x) => !same(x))];
  for (const d of byModel(state.devices)) {
    targets.set(d.key, { label: `${displayName(d)} (conectado${same(d) ? "" : ", outro modelo"})`, same: same(d) });
  }
  for (const k of state.profiles.filter(same)) {
    if (!targets.has(k.key)) targets.set(k.key, { label: `${k.alias || k.name || k.key} (salvo)`, same: true });
  }
  if (!targets.has(model)) targets.set(model, { label: `Próximos controles deste modelo (${p.name})`, same: true, fresh: true });

  const select = el("select", {}, ...[...targets].map(([key, t]) => el("option", { value: key, textContent: t.label })));
  const current = selected();
  select.value = current && same(current) ? current.key : [...targets].find(([, t]) => t.same)[0];
  const note = el("p", { className: "hint" });
  const describe = () => {
    const t = targets.get(select.value);
    note.textContent = t.fresh
      ? "Um controle deste modelo que ainda não tenha perfil vai começar com esta configuração."
      : t.same ? "A configuração atual deste controle será substituída. Se ele já tem apelido, o apelido fica."
        : "Atenção: o perfil é de outro modelo. Os botões podem ficar trocados. A configuração atual será substituída.";
    note.classList.toggle("error", !t.same);
  };
  select.onchange = describe;
  describe();

  const fact = (name, value) => [el("dt", { textContent: name }), el("dd", { textContent: value })];
  const apply = el("button", { className: "btn primary", textContent: "Importar" });
  apply.onclick = async () => {
    apply.disabled = true;
    const key = select.value;
    try {
      const saved = await call("ImportProfile", key, data);
      if (selected()?.key === key) state.dirty = false; // the draft was replaced
      closeDialog();
      await reload();
      toast("Perfil importado", saved.alias || saved.name);
    } catch (e) {
      apply.disabled = false;
      toast("Erro ao importar", e?.message ?? String(e), true);
    }
  };
  showDialog(
    el("h3", { textContent: "Importar perfil" }),
    el("dl", { className: "facts" },
      ...(p.alias ? fact("Apelido", p.alias) : []),
      ...fact("Controle", `${p.name} (${model})`),
      ...fact("Plataforma", platformInfo(p.platform).name),
      ...fact("Botões mapeados", String(Object.keys(p.buttonMap).length || "padrão")),
      ...fact("Zona morta", `${Math.round(p.deadzone * 100)}%${p.invertY ? ", eixo Y invertido" : ""}`)),
    el("label", { className: "field" }, "Aplicar em", select), note,
    el("div", { className: "actions" },
      el("button", { className: "btn ghost", textContent: "Voltar", onclick: openImportDialog }), apply));
}

function loadDraft(d) {
  state.draft = structuredClone(d.profile);
  state.draft.buttonMap = { ...mapOf(d, d.profile) };
  state.dirty = false;
}

function openPanel(id) {
  state.help = false;
  state.selectedId = id;
  state.mappingLogical = null;
  loadDraft(selected());
  $("v-axes").replaceChildren();
  render();
  $("detail").scrollTop = 0;
}

/** Returns to the mosaic; false if the user chose to keep editing. */
function closePanel() {
  if (state.help) {
    state.help = false;
    render();
  }
  if (!state.selectedId) return true;
  if (state.dirty && !confirm("Descartar alterações não salvas?")) return false;
  state.selectedId = null;
  state.mappingLogical = null;
  state.dirty = false;
  render();
  return true;
}

// ---- help -------------------------------------------------------------------

function openHelp(section) {
  if (!closePanel()) return;
  state.help = true;
  render();
  $("detail").scrollTop = 0;
  if (section) {
    const s = $(section);
    s.scrollIntoView({ block: "start" });
    s.focus({ preventScroll: true });
  }
}

function renderHelp() {
  $("help").hidden = !state.help;
  $("h-connected").textContent = state.devices.length
    ? state.devices.map(displayName).join(", ")
    : "nenhum controle";
}

async function rescan() {
  const before = new Set(state.devices.map((d) => d.id));
  await reload(await call("Rescan"));
  const added = state.devices.filter((d) => !before.has(d.id)).length;
  if (!added) toast("Busca concluída", "Nenhum controle novo encontrado.", true);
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
  refreshPower(); // no need to wait for it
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
  $("f-color").oninput = (e) => setColor(e.target.value);
  $("vib-power").oninput = (e) => { $("vib-out").textContent = `${Math.round(e.target.value * 100)}%`; };
  for (const b of document.querySelectorAll("[data-vib]")) b.onclick = () => vibrate(...b.dataset.vib.split(",").map(Number));
  $("vib-stop").onclick = () => call("StopVibration", state.selectedId);
  $("back").onclick = closePanel;
  for (const b of document.querySelectorAll("#arrange button")) b.onclick = () => {
    state.arrange = b.dataset.arrange;
    localStorage.setItem("gpm.arrange", state.arrange);
    renderMosaic();
  };
  new ResizeObserver(arrangeTiles).observe($("tiles"));
  $("save").onclick = save;
  $("steam-apply").onclick = openSteamDialog;
  $("share").onclick = openShareDialog;
  $("import").onclick = openImportDialog;
  $("forget").onclick = async () => {
    const d = selected();
    if (!d || !confirm(`Esquecer o perfil de "${displayName(d)}"?`)) return;
    await call("ForgetProfile", d.key);
    state.dirty = false;
    state.selectedId = null;
    await reload();
  };
  $("map-reset").onclick = () => { state.draft.buttonMap = defaultMap(selected()); markDirty(); renderMapping(); };
  $("rescan").onclick = rescan;
  $("h-rescan").onclick = rescan;
  $("open-help").onclick = () => openHelp();
  const prefs = $("prefs");
  $("open-prefs").onclick = () => prefs.showModal();
  $("close-prefs").onclick = () => prefs.close();
  prefs.onclick = (e) => { // a click outside lands on the dialog itself, beyond its edge
    if (e.target === prefs && e.clientX < prefs.getBoundingClientRect().left) prefs.close();
  };
  const offlineButtons = document.querySelectorAll("#offline-place button");
  bindWindowControls();
  layout();
  $("opt-sidebar").onchange = (e) => {
    state.noSidebar = e.target.checked;
    localStorage.setItem("gpm.noSidebar", state.noSidebar ? "1" : "0");
    layout();
    renderLists();
    renderMosaic();
  };
  for (const b of offlineButtons) b.onclick = () => {
    state.offline = b.dataset.offline;
    localStorage.setItem("gpm.offline", state.offline);
    layout();
    renderLists();
    renderMosaic();
  };
  $("h-back").onclick = closePanel;
  for (const b of document.querySelectorAll("[data-not-found]")) b.onclick = () => openHelp("h-not-found");
  for (const b of document.querySelectorAll("[data-tool]")) b.onclick = async () => {
    try { await call("OpenWindowsTool", b.dataset.tool); }
    catch (e) { toast("Não foi possível abrir", e?.message ?? String(e), true); }
  };
  $("opt-popup").onchange = (e) => call("SetPopupOnChange", e.target.checked);
  const setting = (method, read) => async (e) => {
    try { await call(method, read(e.target)); }
    catch (err) { toast("Não foi possível alterar", err?.message ?? String(err), true); }
    showSettings(await call("GetSettings"));
  };
  $("opt-overlay").onchange = setting("SetOverlay", (t) => t.checked);
  $("opt-corner").onchange = setting("SetOverlayCorner", (t) => t.value);
  $("opt-inputs").onchange = setting("SetOverlayInputs", (t) => t.checked);
  $("opt-colors").onchange = setting("SetColorDrawings", (t) => t.checked);
  $("opt-titlebar").onchange = setting("SetCustomTitleBar", (t) => t.checked);
  $("opt-debug").onchange = setting("SetDebug", (t) => t.checked);
  $("open-logs").onclick = openLogs;
  $("opt-autostart").onchange = async (e) => {
    try { await call("SetAutostart", e.target.checked); }
    catch (err) { e.target.checked = !e.target.checked; toast("Não foi possível alterar", err?.message ?? String(err), true); }
  };
}

function showSettings(v) {
  $("opt-popup").checked = v.popupOnChange;
  $("opt-autostart").checked = v.autostart;
  $("opt-overlay").checked = v.overlay;
  $("opt-corner").value = v.overlayCorner;
  $("opt-inputs").checked = v.overlayInputs;
  $("opt-debug").checked = v.debug;
  $("opt-colors").checked = v.colorDrawings;
  showPadColors(v.colorDrawings);
  if (state.customTitleBar !== v.customTitleBar) {
    state.customTitleBar = v.customTitleBar;
    layout();
    paintMaximised();
  }
  $("overlay-options").hidden = !v.overlay;
}

async function openLogs() {
  try { await call("OpenLogFolder"); }
  catch (e) { toast("Não foi possível abrir a pasta", e?.message ?? String(e), true); }
}

// ---- debug mode report --------------------------------------------------------

function inputProblems(i) {
  const out = [];
  if (i.bounces) out.push(`possível mau contato (${i.bounces}×)`);
  if (i.short) out.push(`toque curto demais (${i.short}×)`);
  if (i.held) out.push("ainda pressionado no fim");
  return out.join(", ");
}

function showSummary(sum) {
  const parts = [
    el("h3", { textContent: "Resumo da gravação" }),
    el("p", { className: "muted", textContent: `${sum.seconds} s gravados.` }),
  ];
  if (sum.error) parts.push(el("p", { className: "error", textContent: `O log pode estar incompleto: ${sum.error}` }));
  for (const d of sum.devices) {
    parts.push(el("h4", { textContent: d.name }));
    if (d.inputs.length) {
      const rows = d.inputs.map((i) => {
        const problem = inputProblems(i);
        return el("tr", { className: problem ? "suspect" : "" },
          el("td", {}, el("span", { className: "mono", textContent: i.input }), i.label ? ` ${i.label}` : ""),
          el("td", { textContent: i.presses }),
          el("td", { textContent: i.maxMs ? `${i.minMs}–${i.maxMs} ms` : "—" }),
          el("td", { textContent: problem || "ok" }));
      });
      parts.push(el("table", { className: "report" },
        el("thead", {}, el("tr", {}, ...["Entrada", "Toques", "Duração", "Situação"].map((t) => el("th", { textContent: t })))),
        el("tbody", {}, ...rows)));
    } else {
      parts.push(el("p", { className: "muted", textContent: "Nenhum botão registrado." }));
    }
    if (d.missing.length) {
      parts.push(el("p", { className: "missing" },
        el("b", { textContent: "Sem registro: " }), d.missing.join(", "),
        el("span", { className: "muted", textContent: " — não apertados, inexistentes neste controle ou com defeito." })));
    }
  }
  parts.push(el("p", { className: "hint mono", textContent: sum.logPath }),
    el("div", { className: "actions" },
      el("button", { className: "btn", textContent: "Abrir pasta", onclick: openLogs }),
      el("button", { className: "btn primary", textContent: "Fechar", onclick: closeDialog })));
  showDialog(...parts);
}

async function init() {
  state.platforms = await call("Platforms");
  $("f-platform").replaceChildren(...state.platforms.map((p) => el("option", { value: p.id, textContent: p.name })));
  renderLayoutOptions();
  showSettings(await call("GetSettings"));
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
  wails.Events.On("settings:changed", (e) => showSettings(e.data));
  wails.Events.On("debug:summary", (e) => showSummary(e.data));

  await bindUpdates();
  await reload();
  onTesterStatus(await call("TesterStatus"));
  await refreshPower();
  setInterval(refreshPower, 1000);
}

init().catch((e) => console.error("init", e));
