// Controller drawings. Each layout is declarative; renderPad() turns it into SVG.
//
// Element kinds (all coordinates in a 400x240 viewBox):
//   btn     { l, shape: "circle"|"rect"|"path", x, y, r | w,h,rx | d, text?: true|"fixed", back?: true }
//           path: x, y place the label. back: drawn before the body, which hides part of it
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

export const LAYOUTS = {
  // Positions taken from a photo of the Series X|S controller.
  xbox: {
    name: "Xbox",
    body: "M200 34.7C176.6 34.7 146.4 35.4 126.3 38.7C109.5 41.4 99.5 44.8 94.1 53.1C81.1 76.6 69.3 108.4 61.3 135.2C54.3 158.7 49.9 178.8 49.9 195.5C49.9 219 60 236.4 77.4 236.4C92.1 236.4 99.5 220.3 121.3 193.8C129.6 183.8 138 176.4 153.1 176.4L246.9 176.4C262 176.4 270.4 183.8 278.7 193.8C300.5 220.3 307.9 236.4 322.6 236.4C340 236.4 350.1 219 350.1 195.5C350.1 178.8 345.7 158.7 338.7 135.2C330.7 108.4 318.9 76.6 305.9 53.1C300.5 44.8 290.5 41.4 273.7 38.7C253.6 35.4 223.4 34.7 200 34.7z",
    elements: [
      { kind: "trigger", l: "l2", x: 98, y: 3, w: 56, h: 12 },
      { kind: "trigger", l: "r2", x: 246, y: 3, w: 56, h: 12 },
      { kind: "btn", l: "l1", shape: "path", back: true, x: 126, y: 28, text: true, d: "M92 54C92 36 104 18 124 18L140 18C150 18 157 24 159 34L159 46z" },
      { kind: "btn", l: "r1", shape: "path", back: true, x: 274, y: 28, text: true, d: "M308 54C308 36 296 18 276 18L260 18C250 18 243 24 241 34L241 46z" },
      { kind: "stick", side: "l", l: "l3", x: 122.9, y: 85.6, r: 19.5, travel: 12 },
      { kind: "stick", side: "r", l: "r3", x: 240.2, y: 130.8, r: 19.5, travel: 12 },
      { kind: "deco", svg: '<circle class="deco" cx="160.5" cy="135" r="24"/>' },
      { kind: "dpad", x: 160.5, y: 135, s: 13.5 },
      ...DIAMOND(277.7, 86.6, 20.4, 10.6),
      { kind: "btn", l: "select", shape: "circle", x: 178, y: 85.6, r: 7 },
      { kind: "btn", l: "start", shape: "circle", x: 222, y: 85.6, r: 7 },
      { kind: "btn", l: "home", shape: "circle", x: 200, y: 55.8, r: 11 },
      // Share button, which Windows does not report.
      { kind: "deco", svg: '<rect class="deco" x="191.5" y="97.5" width="17" height="10" rx="5"/>' },
    ],
  },

  // The DualSense, by eye: no photo to measure. The darker middle is part of its look.
  playstation: {
    name: "PlayStation 5",
    body: "M200 38C180 38 160 37.5 140 37C128 36.5 122 33 108 33C92 33 83 38 77 50C64 76 53 112 47 146C42 176 41 198 47 214C54 233 72 240 84 234C98 226 105 204 115 186C121 175 128 171 141 171L259 171C272 171 279 175 285 186C295 204 302 226 316 234C328 240 346 233 353 214C359 198 358 176 353 146C347 112 336 76 323 50C317 38 308 33 292 33C278 33 272 36.5 260 37C240 37.5 220 38 200 38z",
    colors: { south: "#8fb4ff", east: "#ff7a8a", west: "#f29ad8", north: "#4fd8b8" },
    elements: [
      { kind: "trigger", l: "l2", x: 80, y: 3, w: 52, h: 12 },
      { kind: "trigger", l: "r2", x: 268, y: 3, w: 52, h: 12 },
      { kind: "btn", l: "l1", shape: "path", back: true, x: 105, y: 27, text: true, d: "M80 52C80 27 89 17 104 17L118 17C125 17 130 22 130 30L130 46z" },
      { kind: "btn", l: "r1", shape: "path", back: true, x: 295, y: 27, text: true, d: "M320 52C320 27 311 17 296 17L282 17C275 17 270 22 270 30L270 46z" },
      { kind: "deco", svg: '<path class="deco" d="M147 97L253 97C266 104 281 118 280 140C279 158 270 170 259 171L141 171C130 170 121 158 120 140C119 118 134 104 147 97z"/>' },
      { kind: "deco", svg: '<path class="deco" d="M150 42L250 42C254 42 256 44 255.5 48L251 87C250.5 91 248 93 244 93L156 93C152 93 149.5 91 149 87L144.5 48C144 44 146 42 150 42z"/>' },
      { kind: "dpad", x: 99, y: 86, s: 15.5 },
      ...DIAMOND(301, 86, 22, 11),
      { kind: "btn", l: "select", shape: "rect", x: 131, y: 48, w: 7, h: 15, rx: 3.5 },
      { kind: "btn", l: "start", shape: "rect", x: 262, y: 48, w: 7, h: 15, rx: 3.5 },
      { kind: "stick", side: "l", l: "l3", x: 151, y: 136, r: 20, travel: 12 },
      { kind: "stick", side: "r", l: "r3", x: 249, y: 136, r: 20, travel: 12 },
      { kind: "btn", l: "home", shape: "circle", x: 200, y: 130, r: 8 },
      { kind: "deco", svg: '<rect class="deco" x="192" y="145" width="16" height="5" rx="2.5"/>' },
    ],
  },

  // From a photo of the DualShock 4.
  playstation4: {
    name: "PlayStation 4",
    body: "M200 42.1C182 42.1 153 42.1 132.7 42.1C125.5 42.1 124 35.5 116.8 34.9C103.7 33.7 87.8 33.7 76.2 40.1C68.3 53.1 62.5 72 55 106.8C48.6 138.7 43.4 167.7 43.4 190.9C43.4 219.9 57.3 235 77.6 235C99.4 235 108.1 217 114.7 190.9C118.8 173.5 121.7 158.4 131.3 158.4C135 158.4 135.6 160.4 138.5 161.9C145.8 164.2 155.9 163.6 163.2 159.6C167.5 157 170.4 156.4 176.2 156.4L223.8 156.4C229.6 156.4 232.5 157 236.8 159.6C244.1 163.6 254.2 164.2 261.5 161.9C264.4 160.4 265 158.4 268.7 158.4C278.3 158.4 281.2 173.5 285.3 190.9C291.9 217 300.6 235 322.4 235C342.7 235 356.6 219.9 356.6 190.9C356.6 167.7 351.4 138.7 345 106.8C337.5 72 331.7 53.1 323.8 40.1C312.2 33.7 296.3 33.7 283.2 34.9C276 35.5 274.5 42.1 267.3 42.1C247 42.1 218 42.1 200 42.1z",
    colors: { south: "#8fb4ff", east: "#ff7a8a", west: "#f29ad8", north: "#4fd8b8" },
    elements: [
      { kind: "trigger", l: "l2", x: 80, y: 3, w: 52, h: 12 },
      { kind: "trigger", l: "r2", x: 268, y: 3, w: 52, h: 12 },
      { kind: "btn", l: "l1", shape: "path", back: true, x: 105, y: 28, text: true, d: "M80 50C80 28 89 18 104 18L118 18C125 18 130 23 130 31L130 46z" },
      { kind: "btn", l: "r1", shape: "path", back: true, x: 295, y: 28, text: true, d: "M320 50C320 28 311 18 296 18L282 18C275 18 270 23 270 31L270 46z" },
      { kind: "deco", svg: '<rect class="deco" x="146.5" y="42" width="107" height="51" rx="5"/>' },
      { kind: "dpad", x: 100.5, y: 71, s: 15.5 },
      ...DIAMOND(299.5, 71, 21, 10.6),
      { kind: "btn", l: "select", shape: "rect", x: 131.5, y: 45.5, w: 9, h: 17, rx: 4 },
      { kind: "btn", l: "start", shape: "rect", x: 259.5, y: 45.5, w: 9, h: 17, rx: 4 },
      { kind: "stick", side: "l", l: "l3", x: 148.7, y: 128.5, r: 20, travel: 12 },
      { kind: "stick", side: "r", l: "r3", x: 251.3, y: 128.5, r: 20, travel: 12 },
      { kind: "btn", l: "home", shape: "circle", x: 200, y: 128.5, r: 8 },
    ],
  },

  // From a photo of the Switch Pro Controller.
  switch: {
    name: "Switch Pro",
    body: "M200 37.8C172.5 37.8 150.5 37.2 123 39.1C101 41 84.5 48.8 76.2 59.8C70.8 76.2 62.5 114.8 54.2 161.5C51.5 180.8 50.1 191.8 50.1 205.5C50.1 227.5 63.9 238 78.4 238C94.1 238 101 223.4 109.2 206.9C117.5 189 120.2 176.1 132.6 176.1L267.4 176.1C279.8 176.1 282.5 189 290.8 206.9C299 223.4 305.9 238 321.6 238C336.1 238 349.9 227.5 349.9 205.5C349.9 191.8 348.5 180.8 345.8 161.5C337.5 114.8 329.2 76.2 323.8 59.8C315.5 48.8 299 41 277 39.1C249.5 37.2 227.5 37.8 200 37.8z",
    elements: [
      { kind: "trigger", l: "l2", x: 92, y: 3, w: 58, h: 12 },
      { kind: "trigger", l: "r2", x: 250, y: 3, w: 58, h: 12 },
      { kind: "btn", l: "l1", shape: "path", back: true, x: 121, y: 28, text: true, d: "M86 56C86 28 95 18 110 18L144 18C151 18 156 23 156 31L156 46z" },
      { kind: "btn", l: "r1", shape: "path", back: true, x: 279, y: 28, text: true, d: "M314 56C314 28 305 18 290 18L256 18C249 18 244 23 244 31L244 46z" },
      { kind: "stick", side: "l", l: "l3", x: 116.9, y: 91.9, r: 20.5, travel: 12 },
      { kind: "stick", side: "r", l: "r3", x: 239.3, y: 133.2, r: 20.5, travel: 12 },
      { kind: "dpad", x: 153.5, y: 133.7, s: 14.5 },
      ...DIAMOND(279.2, 91.9, 21.5, 10.8),
      { kind: "btn", l: "select", shape: "circle", x: 162.9, y: 69.1, r: 7, text: true },
      { kind: "btn", l: "start", shape: "circle", x: 237.1, y: 69.1, r: 7, text: true },
      { kind: "btn", l: "home", shape: "circle", x: 221.2, y: 91.9, r: 8 },
      { kind: "deco", svg: '<rect class="deco" x="172.8" y="85.9" width="12" height="12" rx="3"/>' },
    ],
  },

  // From a photo of the iPega SW023.
  ipega: {
    name: "iPega SW023",
    body: "M200 39.1C188.4 39.1 177.4 38.9 165.3 38.3C152.7 36.6 138.9 36.6 125.2 37.8C100.4 40.5 81.2 62.5 70.2 87.2C56.4 117.5 50.4 147.8 50.4 175.2C50.4 216.5 60.6 238 79.8 238C100.4 238 111.4 208.3 127.9 190.4C136.2 180.8 141.7 177.7 155.4 177.7L244.6 177.7C258.3 177.7 263.8 180.8 272.1 190.4C288.6 208.3 299.6 238 320.2 238C339.4 238 349.6 216.5 349.6 175.2C349.6 147.8 343.6 117.5 329.8 87.2C318.8 62.5 299.6 40.5 274.8 37.8C261.1 36.6 247.3 36.6 234.7 38.3C222.6 38.9 211.6 39.1 200 39.1z",
    elements: [
      { kind: "trigger", l: "l2", x: 94, y: 3, w: 54, h: 12 },
      { kind: "trigger", l: "r2", x: 252, y: 3, w: 54, h: 12 },
      { kind: "btn", l: "l1", shape: "path", back: true, x: 120, y: 29, text: true, d: "M90 62C90 29 99 19 114 19L138 19C145 19 150 24 150 32L150 44z" },
      { kind: "btn", l: "r1", shape: "path", back: true, x: 280, y: 29, text: true, d: "M310 62C310 29 301 19 286 19L262 19C255 19 250 24 250 32L250 44z" },
      { kind: "deco", svg: '<path class="deco" d="M165.3 38.6L181.6 55.9L218.4 55.9L234.7 38.6z"/>' },
      { kind: "stick", side: "l", l: "l3", x: 115.6, y: 85.1, r: 19, travel: 12 },
      { kind: "stick", side: "r", l: "r3", x: 238.8, y: 130.7, r: 19, travel: 12 },
      { kind: "dpad", x: 161, y: 133.5, s: 15.5 },
      ...DIAMOND(283.3, 86.2, 20.3, 10.4),
      { kind: "btn", l: "select", shape: "circle", x: 161.5, y: 68.8, r: 7, text: true },
      { kind: "btn", l: "start", shape: "circle", x: 237.1, y: 68.8, r: 7, text: true },
      { kind: "deco", svg: '<rect class="deco" x="173.2" y="86.6" width="14" height="14" rx="7"/>' },
      { kind: "btn", l: "home", shape: "circle", x: 219, y: 93.3, r: 7 },
      { kind: "deco", svg: '<rect class="deco" x="192" y="147.5" width="16" height="16" rx="8"/>' },
    ],
  },

  // From a photo of the Wii Remote, turned to how it is held sideways.
  wii: {
    name: "Wii Remote (deitado)",
    body: "M27 86h346a9 9 0 0 1 9 9v70a9 9 0 0 1-9 9H27a9 9 0 0 1-9-9V95a9 9 0 0 1 9-9z",
    elements: [
      { kind: "deco", svg: '<rect class="deco" x="27.4" y="149" width="10" height="10" rx="5"/>' },
      { kind: "dpad", x: 74.5, y: 130, s: 15.3 },
      { kind: "btn", l: "north", shape: "circle", x: 130, y: 130, r: 14.4, text: true },
      { kind: "btn", l: "select", shape: "circle", x: 189.5, y: 155, r: 7.5, text: true },
      { kind: "btn", l: "home", shape: "circle", x: 189.5, y: 130, r: 7.5 },
      { kind: "btn", l: "start", shape: "circle", x: 189.5, y: 105, r: 7.5, text: true },
      { kind: "deco", svg: '<rect class="deco" x="213" y="119" width="38" height="22" rx="4"/>' },
      { kind: "btn", l: "south", shape: "circle", x: 285.3, y: 130, r: 11.5, text: true },
      { kind: "btn", l: "east", shape: "circle", x: 317, y: 130, r: 11.5, text: true },
      { kind: "deco", svg: '<rect class="deco" x="343" y="102.5" width="5" height="5" rx="1"/>' },
      { kind: "deco", svg: '<rect class="deco" x="343" y="119.2" width="5" height="5" rx="1"/>' },
      { kind: "deco", svg: '<rect class="deco" x="343" y="135.8" width="5" height="5" rx="1"/>' },
      { kind: "deco", svg: '<rect class="deco" x="343" y="152.5" width="5" height="5" rx="1"/>' },
      // B is the trigger underneath; drawn below the remote.
      { kind: "btn", l: "west", shape: "rect", x: 108, y: 188, w: 44, h: 20, rx: 8, text: true },
      { kind: "text", x: 130, y: 222, value: "gatilho (atrás)", size: 9 },
    ],
  },

  // From a photo of the GameCube controller.
  gamecube: {
    name: "GameCube",
    body: "M200 33C175 33 151.2 38.9 132.2 47.2C103.6 47.2 72.7 65.1 72.7 96C72.7 115.1 67.4 165 67.4 193.6C67.4 224.5 75.1 238.1 84.6 238.1C101.2 238.1 107.2 207.9 111.9 179.3C113.6 165 116 157.9 119.1 155.5C125 162.7 128.6 174.6 134.6 180.5C146.4 191.2 167.9 191.2 179.8 180.5C194.1 167.4 192.9 148.4 179.8 131.7C173.8 123.4 169.1 122.2 172.6 119.3C179.8 116.2 189.3 115.5 200 115.5C210.7 115.5 220.2 116.2 227.4 119.3C230.9 122.2 226.2 123.4 220.2 131.7C207.1 148.4 205.9 167.4 220.2 180.5C232.1 191.2 253.6 191.2 265.4 180.5C271.4 174.6 275 162.7 280.9 155.5C284 157.9 286.4 165 288.1 179.3C292.8 207.9 298.8 238.1 315.4 238.1C324.9 238.1 332.6 224.5 332.6 193.6C332.6 165 327.3 115.1 327.3 96C327.3 65.1 296.4 47.2 267.8 47.2C248.8 38.9 225 33 200 33z",
    elements: [
      { kind: "trigger", l: "l2", x: 84, y: 8, w: 60, h: 13 },
      { kind: "trigger", l: "r2", x: 256, y: 8, w: 60, h: 13 },
      { kind: "btn", l: "r1", shape: "path", back: true, x: 287, y: 36, text: true, d: "M316 66C316 35 307 25 292 25L272 25C265 25 260 30 260 38L260 48z" },
      { kind: "stick", side: "l", l: "l3", x: 119.1, y: 96, r: 21, travel: 12 },
      { kind: "btn", l: "start", shape: "circle", x: 200, y: 98.9, r: 6.5 },
      { kind: "btn", l: "south", shape: "circle", x: 281.4, y: 96, r: 16, text: true, fill: "#3ecf8e" },
      { kind: "btn", l: "west", shape: "circle", x: 251.4, y: 110.8, r: 10.3, text: true, fill: "#ff6b6b" },
      { kind: "btn", l: "east", shape: "rect", x: 304.5, y: 75, w: 14, h: 31, rx: 7, text: true },
      { kind: "btn", l: "north", shape: "rect", x: 259, y: 62, w: 29, h: 13, rx: 6, text: true },
      { kind: "dpad", x: 156, y: 153.9, s: 12 },
      { kind: "stick", side: "r", l: "r3", x: 243.6, y: 154.3, r: 19, travel: 10, dot: "#f5c524", label: "C" },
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

  // From a photo of a GameSir controller.
  generic: {
    name: "Genérico",
    body: "M200 37.1C169.5 37.1 155.9 37.1 139.6 37.4C117.9 38.5 101.5 40.4 93.9 48C84.7 57.5 78.4 69.7 73 86.1C63.5 116 52.6 154.1 49.3 181.3C46.6 208.5 55.3 237.6 77.1 237.6C92 237.6 98.8 222.1 109.7 203C126 175.8 131.5 165.8 150.5 165.8L249.5 165.8C268.5 165.8 274 175.8 290.3 203C301.2 222.1 308 237.6 322.9 237.6C344.7 237.6 353.4 208.5 350.7 181.3C347.4 154.1 336.5 116 327 86.1C321.6 69.7 315.3 57.5 306.1 48C298.5 40.4 282.1 38.5 260.4 37.4C244.1 37.1 230.5 37.1 200 37.1z",
    elements: [
      { kind: "trigger", l: "l2", x: 98, y: 3, w: 54, h: 12 },
      { kind: "trigger", l: "r2", x: 248, y: 3, w: 54, h: 12 },
      { kind: "btn", l: "l1", shape: "path", back: true, x: 121.5, y: 28, text: true, d: "M97 54C97 28 106 18 121 18L134 18C141 18 146 23 146 31L146 46z" },
      { kind: "btn", l: "r1", shape: "path", back: true, x: 278.5, y: 28, text: true, d: "M303 54C303 28 294 18 279 18L266 18C259 18 254 23 254 31L254 46z" },
      { kind: "stick", side: "l", l: "l3", x: 119.2, y: 79.3, r: 20, travel: 12 },
      { kind: "stick", side: "r", l: "r3", x: 239.7, y: 116.8, r: 20, travel: 12 },
      { kind: "dpad", x: 160.8, y: 116.8, s: 15 },
      ...DIAMOND(279.7, 81.5, 19.5, 10.2),
      { kind: "btn", l: "select", shape: "rect", x: 166.4, y: 50.3, w: 8, h: 15, rx: 4 },
      { kind: "btn", l: "start", shape: "rect", x: 225.6, y: 50.3, w: 8, h: 15, rx: 4 },
      { kind: "btn", l: "home", shape: "circle", x: 200, y: 52, r: 9 },
      { kind: "deco", svg: '<rect class="deco" x="191.5" y="66.5" width="17" height="8" rx="4"/>' },
      { kind: "deco", svg: '<rect class="deco" x="191.5" y="130.5" width="17" height="8" rx="4"/>' },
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

export const LAYOUT_ORDER = ["xbox", "playstation", "playstation4", "switch", "ipega", "wii", "gamecube", "steam", "arcade", "generic"];

// Product ids of the PlayStation 4 controllers and of their USB adapter; the
// others are drawn as a DualSense.
const DUALSHOCK4 = new Set(["05C4", "09CC", "0BA0"]);

/** Default drawing for a profile. */
export function defaultLayout({ platform, vid, pid }) {
  if (platform === "playstation" && vid === "054C" && DUALSHOCK4.has(pid)) return "playstation4";
  return LAYOUTS[platform] ? platform : "generic";
}

const esc = (s) => String(s ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);

/** Builds the SVG markup of a layout, labelled with a platform's button names. */
export function renderPad(svg, layoutId, faces) {
  const layout = LAYOUTS[layoutId] ?? LAYOUTS.generic;
  const out = [];
  const label = (el) => esc(el.label ?? faces[el.l] ?? "");
  const textColor = (el) => layout.colors?.[el.l] ? ` style="fill:${layout.colors[el.l]}"` : "";

  const back = layout.elements.filter((el) => el.back);
  const front = layout.elements.filter((el) => !el.back);
  for (const el of [...back, { kind: "body" }, ...front]) {
    switch (el.kind) {
      case "body":
        out.push(`<path class="body" d="${layout.body}"/>`);
        break;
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
        if (el.shape === "path") {
          out.push(`<path class="btn-shape" data-logical="${el.l}" d="${el.d}"${fill}/>`);
          if (el.text) out.push(`<text class="lbl" x="${el.x}" y="${el.y + 4}"${textColor(el)}>${label(el)}</text>`);
        } else if (el.shape === "circle") {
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
