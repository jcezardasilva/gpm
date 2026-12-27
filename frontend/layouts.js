// Controller drawings. Each layout is declarative; renderPad() turns it into SVG.
//
// Element kinds (all coordinates in a 400x240 viewBox):
//   btn     { l, shape: "circle"|"rect", x, y, r | w,h,rx, text?: true|"fixed" }
//   trigger { l, x, y, w, h }                 analog bar, filled by the trigger axis
//   stick   { side: "l"|"r", l, x, y, r, travel, hat?: true }   hat: also moved by the d-pad
//   dpad    { x, y, s }                       four arms centered on x,y, arm size s
//   deco    { svg }                           static decoration (no input)
//   text    { x, y, value, size? }            static label
// `l` is the logical button. Text comes from the platform's labels unless `label` is set.

const DIAMOND = (cx, cy, d, r) => [
  { kind: "btn", l: "north", shape: "circle", x: cx, y: cy - d, r, text: true },
  { kind: "btn", l: "south", shape: "circle", x: cx, y: cy + d, r, text: true },
  { kind: "btn", l: "west", shape: "circle", x: cx - d, y: cy, r, text: true },
  { kind: "btn", l: "east", shape: "circle", x: cx + d, y: cy, r, text: true },
];

const SHOULDERS = (y = 26) => [
  { kind: "trigger", l: "l2", x: 58, y: y - 20, w: 80, h: 12 },
  { kind: "trigger", l: "r2", x: 262, y: y - 20, w: 80, h: 12 },
  { kind: "btn", l: "l1", shape: "rect", x: 58, y, w: 80, h: 16, rx: 6, text: true },
  { kind: "btn", l: "r1", shape: "rect", x: 262, y, w: 80, h: 16, rx: 6, text: true },
];

const PAD_BODY = "M70 50h260c40 0 62 30 66 70l4 60c2 30-30 44-52 22l-30-30H118l-30 30c-22 22-54 8-52-22l4-60c4-40 26-70 30-70z";

export const LAYOUTS = {
  xbox: {
    name: "Xbox",
    body: PAD_BODY,
    elements: [
      ...SHOULDERS(),
      { kind: "stick", side: "l", l: "l3", x: 112, y: 104, r: 24, travel: 15 },
      { kind: "dpad", x: 160, y: 158, s: 18 },
      { kind: "stick", side: "r", l: "r3", x: 245, y: 160, r: 24, travel: 15 },
      ...DIAMOND(300, 108, 24, 12),
      { kind: "btn", l: "select", shape: "circle", x: 176, y: 108, r: 7 },
      { kind: "btn", l: "start", shape: "circle", x: 224, y: 108, r: 7 },
      { kind: "btn", l: "home", shape: "circle", x: 200, y: 78, r: 12 },
    ],
  },

  playstation: {
    name: "PlayStation",
    body: PAD_BODY,
    colors: { south: "#8fb4ff", east: "#ff7a8a", west: "#f29ad8", north: "#4fd8b8" },
    elements: [
      ...SHOULDERS(),
      { kind: "deco", svg: '<rect class="deco" x="158" y="58" width="84" height="46" rx="8"/>' },
      { kind: "dpad", x: 100, y: 106, s: 19 },
      ...DIAMOND(300, 106, 25, 12),
      { kind: "btn", l: "select", shape: "rect", x: 140, y: 66, w: 10, h: 18, rx: 4 },
      { kind: "btn", l: "start", shape: "rect", x: 250, y: 66, w: 10, h: 18, rx: 4 },
      { kind: "btn", l: "home", shape: "circle", x: 200, y: 128, r: 8 },
      { kind: "stick", side: "l", l: "l3", x: 150, y: 162, r: 24, travel: 15 },
      { kind: "stick", side: "r", l: "r3", x: 250, y: 162, r: 24, travel: 15 },
    ],
  },

  switch: {
    name: "Switch Pro",
    body: PAD_BODY,
    elements: [
      ...SHOULDERS(),
      { kind: "stick", side: "l", l: "l3", x: 112, y: 104, r: 24, travel: 15 },
      { kind: "dpad", x: 160, y: 158, s: 18 },
      { kind: "stick", side: "r", l: "r3", x: 245, y: 160, r: 24, travel: 15 },
      ...DIAMOND(300, 108, 24, 12),
      { kind: "btn", l: "select", shape: "circle", x: 172, y: 80, r: 7, text: true },
      { kind: "btn", l: "start", shape: "circle", x: 228, y: 80, r: 7, text: true },
      { kind: "btn", l: "home", shape: "circle", x: 216, y: 114, r: 9 },
      { kind: "deco", svg: '<rect class="deco" x="176" y="106" width="16" height="16" rx="3"/>' },
    ],
  },

  wii: {
    name: "Wii Remote (deitado)",
    body: "M40 82h320a22 22 0 0 1 22 22v52a22 22 0 0 1-22 22H40a22 22 0 0 1-22-22v-52a22 22 0 0 1 22-22z",
    elements: [
      { kind: "deco", svg: '<rect class="deco" x="354" y="112" width="10" height="36" rx="3"/>' },
      { kind: "dpad", x: 86, y: 130, s: 17 },
      { kind: "btn", l: "north", shape: "circle", x: 150, y: 130, r: 14, text: true },
      { kind: "btn", l: "select", shape: "circle", x: 196, y: 130, r: 7, text: true },
      { kind: "btn", l: "home", shape: "circle", x: 218, y: 130, r: 8 },
      { kind: "btn", l: "start", shape: "circle", x: 240, y: 130, r: 7, text: true },
      { kind: "btn", l: "south", shape: "circle", x: 284, y: 130, r: 12, text: true },
      { kind: "btn", l: "east", shape: "circle", x: 320, y: 130, r: 12, text: true },
      // B is the trigger underneath; drawn below the remote.
      { kind: "btn", l: "west", shape: "rect", x: 128, y: 190, w: 44, h: 20, rx: 8, text: true },
      { kind: "text", x: 150, y: 224, value: "gatilho (atrás)", size: 9 },
    ],
  },

  gamecube: {
    name: "GameCube",
    body: "M78 54h244c34 0 56 26 62 62l6 56c3 28-26 42-48 22l-26-26H128l-26 26c-22 20-51 6-48-22l6-56c6-36 28-62 62-62z",
    elements: [
      { kind: "trigger", l: "l2", x: 58, y: 14, w: 86, h: 14 },
      { kind: "trigger", l: "r2", x: 256, y: 14, w: 86, h: 14 },
      { kind: "btn", l: "r1", shape: "rect", x: 270, y: 34, w: 62, h: 12, rx: 5, text: true },
      { kind: "stick", side: "l", l: "l3", x: 112, y: 104, r: 26, travel: 16 },
      { kind: "btn", l: "start", shape: "circle", x: 200, y: 104, r: 8 },
      { kind: "btn", l: "south", shape: "circle", x: 296, y: 110, r: 17, text: true, fill: "#3ecf8e" },
      { kind: "btn", l: "west", shape: "circle", x: 266, y: 132, r: 10, text: true, fill: "#ff6b6b" },
      { kind: "btn", l: "east", shape: "rect", x: 320, y: 90, w: 14, h: 34, rx: 7, text: true },
      { kind: "btn", l: "north", shape: "rect", x: 278, y: 78, w: 34, h: 13, rx: 6, text: true },
      { kind: "dpad", x: 150, y: 168, s: 14 },
      { kind: "stick", side: "r", l: "r3", x: 248, y: 168, r: 20, travel: 11, dot: "#f5c524", label: "C" },
    ],
  },

  steam: {
    name: "Steam Deck",
    body: "M30 50h340a24 24 0 0 1 24 24v104a24 24 0 0 1-24 24H30a24 24 0 0 1-24-24V74a24 24 0 0 1 24-24z",
    elements: [
      { kind: "trigger", l: "l2", x: 24, y: 10, w: 72, h: 12 },
      { kind: "trigger", l: "r2", x: 304, y: 10, w: 72, h: 12 },
      { kind: "btn", l: "l1", shape: "rect", x: 24, y: 28, w: 72, h: 14, rx: 6, text: true },
      { kind: "btn", l: "r1", shape: "rect", x: 304, y: 28, w: 72, h: 14, rx: 6, text: true },
      { kind: "deco", svg: '<rect class="screen" x="112" y="62" width="176" height="104" rx="6"/>' },
      { kind: "dpad", x: 50, y: 92, s: 14 },
      { kind: "stick", side: "l", l: "l3", x: 76, y: 140, r: 18, travel: 10 },
      ...DIAMOND(350, 92, 18, 9),
      { kind: "stick", side: "r", l: "r3", x: 324, y: 140, r: 18, travel: 10 },
      { kind: "deco", svg: '<rect class="deco" x="120" y="174" width="44" height="22" rx="5"/><rect class="deco" x="236" y="174" width="44" height="22" rx="5"/>' },
      { kind: "btn", l: "select", shape: "rect", x: 26, y: 58, w: 14, h: 9, rx: 3 },
      { kind: "btn", l: "start", shape: "rect", x: 360, y: 58, w: 14, h: 9, rx: 3 },
      { kind: "btn", l: "home", shape: "rect", x: 26, y: 176, w: 20, h: 12, rx: 4 },
    ],
  },

  generic: {
    name: "Genérico",
    body: PAD_BODY,
    elements: [
      ...SHOULDERS(),
      { kind: "dpad", x: 94, y: 113, s: 20 },
      ...DIAMOND(300, 113, 27, 13),
      { kind: "btn", l: "select", shape: "rect", x: 160, y: 84, w: 26, h: 12, rx: 6 },
      { kind: "btn", l: "start", shape: "rect", x: 214, y: 84, w: 26, h: 12, rx: 6 },
      { kind: "btn", l: "home", shape: "circle", x: 200, y: 112, r: 9 },
      { kind: "stick", side: "l", l: "l3", x: 150, y: 160, r: 26, travel: 16 },
      { kind: "stick", side: "r", l: "r3", x: 250, y: 160, r: 26, travel: 16 },
    ],
  },

  arcade: {
    name: "Arcade",
    body: "M24 46h352a16 16 0 0 1 16 16v138a16 16 0 0 1-16 16H24a16 16 0 0 1-16-16V62a16 16 0 0 1 16-16z",
    elements: [
      { kind: "btn", l: "home", shape: "circle", x: 300, y: 64, r: 6 },
      { kind: "btn", l: "select", shape: "rect", x: 322, y: 59, w: 18, h: 10, rx: 4 },
      { kind: "btn", l: "start", shape: "rect", x: 348, y: 59, w: 18, h: 10, rx: 4 },
      // Ball-top lever: follows the d-pad (digital sticks) and the left stick.
      { kind: "stick", side: "l", l: "l3", x: 96, y: 134, r: 40, travel: 24, hat: true, ball: true },
      // Vewlix: top row 1-4 slightly arched, bottom row 5-8 offset left.
      { kind: "btn", l: "west", shape: "circle", x: 196, y: 112, r: 15, text: true },
      { kind: "btn", l: "north", shape: "circle", x: 236, y: 102, r: 15, text: true },
      { kind: "btn", l: "r1", shape: "circle", x: 276, y: 102, r: 15, text: true },
      { kind: "btn", l: "l1", shape: "circle", x: 316, y: 108, r: 15, text: true },
      { kind: "btn", l: "south", shape: "circle", x: 190, y: 156, r: 15, text: true },
      { kind: "btn", l: "east", shape: "circle", x: 230, y: 146, r: 15, text: true },
      { kind: "btn", l: "r2", shape: "circle", x: 270, y: 146, r: 15, text: true },
      { kind: "btn", l: "l2", shape: "circle", x: 310, y: 152, r: 15, text: true },
    ],
  },
};

export const LAYOUT_ORDER = ["xbox", "playstation", "switch", "wii", "gamecube", "steam", "arcade", "generic"];

/** Default drawing for a platform. */
export const layoutForPlatform = (platform) => (LAYOUTS[platform] ? platform : "generic");

const esc = (s) => String(s ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);

/** Builds the SVG markup of a layout, labelled with a platform's button names. */
export function renderPad(svg, layoutId, faces) {
  const layout = LAYOUTS[layoutId] ?? LAYOUTS.generic;
  const out = [`<path class="body" d="${layout.body}"/>`];
  const label = (el) => esc(el.label ?? faces[el.l] ?? "");
  const textColor = (el) => layout.colors?.[el.l] ? ` style="fill:${layout.colors[el.l]}"` : "";

  for (const el of layout.elements) {
    switch (el.kind) {
      case "deco":
        out.push(el.svg);
        break;
      case "text":
        out.push(`<text class="lbl muted-lbl" x="${el.x}" y="${el.y}" style="font-size:${el.size ?? 10}px">${esc(el.value)}</text>`);
        break;
      case "trigger":
        out.push(`<rect class="trigger btn-shape" data-logical="${el.l}" x="${el.x}" y="${el.y}" width="${el.w}" height="${el.h}" rx="4"/>`,
          `<rect class="trigger-fill" data-fill="${el.l}" data-w="${el.w}" x="${el.x}" y="${el.y}" width="0" height="${el.h}" rx="4"/>`,
          `<text class="lbl small" x="${el.x + el.w / 2}" y="${el.y + el.h - 3}">${label(el)}</text>`);
        break;
      case "dpad": {
        const { x, y, s } = el, h = s / 2;
        out.push(
          `<rect class="btn-shape" data-logical="dpad_up" x="${x - h}" y="${y - h - s}" width="${s}" height="${s}" rx="3"/>`,
          `<rect class="btn-shape" data-logical="dpad_down" x="${x - h}" y="${y + h}" width="${s}" height="${s}" rx="3"/>`,
          `<rect class="btn-shape" data-logical="dpad_left" x="${x - h - s}" y="${y - h}" width="${s}" height="${s}" rx="3"/>`,
          `<rect class="btn-shape" data-logical="dpad_right" x="${x + h}" y="${y - h}" width="${s}" height="${s}" rx="3"/>`,
          `<rect class="dpad-center" x="${x - h}" y="${y - h}" width="${s}" height="${s}"/>`);
        break;
      }
      case "stick": {
        const dotR = el.ball ? el.r * 0.42 : el.r * 0.4;
        out.push(
          `<circle class="stick-ring btn-shape" data-logical="${el.l}" cx="${el.x}" cy="${el.y}" r="${el.r}"/>`,
          el.ball ? `<line class="lever" data-lever="${el.side}" x1="${el.x}" y1="${el.y}" x2="${el.x}" y2="${el.y}"/>` : "",
          `<circle class="stick-dot${el.ball ? " ball" : ""}" data-stick="${el.side}" data-cx="${el.x}" data-cy="${el.y}" data-travel="${el.travel}"${el.hat ? ' data-hat="1"' : ""} cx="${el.x}" cy="${el.y}" r="${dotR}"${el.dot ? ` style="fill:${el.dot}"` : ""}/>`,
          el.label ? `<text class="lbl" x="${el.x}" y="${el.y + 4}">${esc(el.label)}</text>` : "");
        break;
      }
      case "btn": {
        const fill = el.fill ? ` style="fill:${el.fill}"` : "";
        if (el.shape === "circle") {
          out.push(`<circle class="btn-shape" data-logical="${el.l}" cx="${el.x}" cy="${el.y}" r="${el.r}"${fill}/>`);
          if (el.text) out.push(`<text class="lbl" x="${el.x}" y="${el.y + 4}"${textColor(el)}>${label(el)}</text>`);
        } else {
          out.push(`<rect class="btn-shape" data-logical="${el.l}" x="${el.x}" y="${el.y}" width="${el.w}" height="${el.h}" rx="${el.rx ?? 4}"${fill}/>`);
          if (el.text) out.push(`<text class="lbl" x="${el.x + el.w / 2}" y="${el.y + el.h / 2 + 4}"${textColor(el)}>${label(el)}</text>`);
        }
        break;
      }
    }
  }
  svg.innerHTML = out.join("");
}

/** Logical buttons a layout actually draws (used to dim rows in the mapping table). */
export function layoutButtons(layoutId) {
  const layout = LAYOUTS[layoutId] ?? LAYOUTS.generic;
  const set = new Set();
  for (const el of layout.elements) {
    if (el.kind === "dpad") ["dpad_up", "dpad_down", "dpad_left", "dpad_right"].forEach((l) => set.add(l));
    else if (el.l) set.add(el.l);
  }
  return set;
}
