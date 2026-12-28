// Pieces used by both the main window (app.js) and the overlay (overlay.js).
import { LAYOUTS, layoutForPlatform, renderPad } from "./layouts.js";

const call = (method, ...args) => wails.Call.ByName(`main.GPMService.${method}`, ...args);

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

const displayName = (d) => d.profile?.alias || d.name;
/** The color the user chose for a controller, or its platform's. */
const colorOf = (profile) => profile.color || `var(--${profile.platform || "generic"})`;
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

function padSvg(d, platforms) {
  const p = d.profile;
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "0 0 400 240");
  svg.setAttribute("class", "pad");
  svg.setAttribute("role", "img");
  svg.setAttribute("aria-label", `Estado de ${displayName(d)}`);
  renderPad(svg, layoutOf(p), platformOf(platforms, p.platform).faces);
  tintPad(svg, p);
  return svg;
}

const platformOf = (platforms, id) => platforms.find((p) => p.id === id) || platforms.at(-1);

/** Gives a drawing the color of its controller. The page's "plain-pads" class ignores it. */
function tintPad(svg, profile) {
  svg.style.setProperty("--pad-color", colorOf(profile));
}

const showPadColors = (on) => document.body.classList.toggle("plain-pads", !on);

// ---- live state -------------------------------------------------------------

const HAT_DIRS = { 0: ["dpad_up"], 45: ["dpad_up", "dpad_right"], 90: ["dpad_right"], 135: ["dpad_down", "dpad_right"],
  180: ["dpad_down"], 225: ["dpad_down", "dpad_left"], 270: ["dpad_left"], 315: ["dpad_up", "dpad_left"] };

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

export { call, defaultMap, displayName, colorOf, layoutOf, mapOf, el, padSvg, platformOf, showPadColors, tintPad, HAT_DIRS, IDLE, paintPad };
