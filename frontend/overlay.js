// Overlay window: which controllers are connected and, in debug mode, what is
// being recorded.
import { call, colorOf, displayName, el, IDLE, mapOf, padSvg, paintPad, showPadColors } from "./shared.js";

const $ = (id) => document.getElementById(id);
const LOG_LINES = 7;

let platforms = [];
let devices = [];
const cards = new Map(); // device id -> { root, svg }
const live = new Map();  // device id -> last tester state
let turningOff = new Set(); // ids of the controllers about to turn themselves off
let visible = false;
let warnings = 0;
let showInputs = false; // until the settings say otherwise

function render() {
  cards.clear();
  $("list").replaceChildren(...devices.map((d) => {
    const svg = padSvg(d, platforms);
    const root = el("div", { className: "chip-card" }, svg, el("div", { className: "text" },
      el("div", { className: "name", textContent: displayName(d) }),
      el("div", { className: "off-note", textContent: "Sem uso: vai desligar em cerca de 1 min" })));
    root.classList.toggle("turning-off", turningOff.has(d.id));
    root.style.setProperty("--c", colorOf(d.profile));
    cards.set(d.id, { root, svg });
    return root;
  }));
  if (!devices.length) $("list").append(el("div", { className: "chip-card none", textContent: "Nenhum controle conectado" }));
  devices.forEach(paint);
}

function paint(d) {
  const card = cards.get(d.id);
  const st = (showInputs && live.get(d.id)) || IDLE;
  const on = paintPad(card.svg, st, d.profile, mapOf(d, d.profile));
  card.root.classList.toggle("pressing", on.size > 0 || (st.buttons ?? []).length > 0);
}

async function refreshPower() {
  if (!visible || !devices.length) return;
  const list = await call("PowerStatus");
  turningOff = new Set(list.filter((p) => p.turningOff).map((p) => p.deviceId));
  for (const [id, card] of cards) card.root.classList.toggle("turning-off", turningOff.has(id));
}

let scheduled = false;
function schedule() {
  if (scheduled) return;
  scheduled = true;
  requestAnimationFrame(() => { scheduled = false; devices.forEach(paint); });
}

function setDevices(list) {
  devices = list ?? [];
  for (const id of [...live.keys()]) if (!devices.some((d) => d.id === id)) live.delete(id);
  render();
}

function showSettings(v) {
  visible = v.overlay;
  document.body.classList.toggle("right", v.overlayCorner.endsWith("right"));
  document.body.classList.toggle("bottom", v.overlayCorner.startsWith("bottom"));
  showInputs = v.overlayInputs;
  showPadColors(v.colorDrawings);
  if (!showInputs) $("log").replaceChildren();
  schedule();
  if (v.debug && $("debug").hidden) {
    warnings = 0;
    $("warns").textContent = "";
    $("log").replaceChildren();
  }
  $("debug").hidden = !v.debug;
}

function onDebugEvent(e) {
  if (e.note?.startsWith("possível") || e.note?.startsWith("toque")) {
    warnings++;
    $("warns").textContent = `⚠ ${warnings}`;
  }
  if (!showInputs) return; // still counted and recorded, but not revealed
  const input = e.input ? ` ${e.input}${e.label ? ` (${e.label})` : ""}` : "";
  const ms = e.kind === "soltou" && e.ms >= 0 ? ` ${e.ms} ms` : "";
  $("log").append(el("li", { className: e.note ? "warn" : "" }, `${e.device}: ${e.kind}`, el("b", { textContent: input }), ms, e.note ? ` — ${e.note}` : ""));
  while ($("log").children.length > LOG_LINES) $("log").firstChild.remove();
}

async function init() {
  wails.Events.On("devices:changed", (e) => setDevices(e.data));
  wails.Events.On("profiles:changed", async () => setDevices(await call("ListDevices")));
  wails.Events.On("settings:changed", (e) => showSettings(e.data));
  wails.Events.On("tester:state", (e) => { live.set(e.data.deviceId, e.data); schedule(); });
  wails.Events.On("tester:status", (e) => {
    for (const s of e.data ?? []) if (!s.running) live.delete(s.deviceId);
    schedule();
  });
  wails.Events.On("debug:event", (e) => onDebugEvent(e.data));
  platforms = await call("Platforms");
  showSettings(await call("GetSettings"));
  setDevices(await call("ListDevices"));
  setInterval(() => refreshPower().catch((e) => console.error("power", e)), 1000);
}

init().catch((e) => console.error("overlay init", e));
