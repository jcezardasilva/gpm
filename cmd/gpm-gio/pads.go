package main

import (
	"image/color"
	"maps"
	"math"
	"strconv"

	"gioui.org/f32"

	"gpm/internal/core"
	"gpm/internal/devices"
	"gpm/internal/profiles"
	"gpm/internal/tester"
)

// Controller drawings, ported from frontend/layouts.js and shared.js. All
// coordinates are in a 400x240 box.

const padW, padH = 400, 240

// canvas paints a drawing in the 400x240 box.
type canvas interface {
	fill(p path, c color.NRGBA)
	stroke(p path, width float32, c color.NRGBA)
	// text is centered on x, with its baseline on y.
	text(s string, x, y, size float32, bold bool, c color.NRGBA)
}

type elemKind int

const (
	kBtn     elemKind = iota // its shape, a circle if r > 0, or a rectangle
	kTrigger                 // bar filled by the trigger axis
	kStick
	kDpad
	kDeco
	kScreen
	kText
)

type elem struct {
	kind       elemKind
	l          string // logical button
	x, y       float32
	r          float32
	w, h, rx   float32
	shape      path // of a button or decoration that is neither; x, y place its label
	back       bool // partly hidden by the body
	text       bool // shows the platform's label
	label      string
	fill       string
	right      bool // right stick
	travel     float32
	hat        bool // also moved by the d-pad
	ball       bool
	dot        string
	labelSize  float32
	labelColor string
}

type padLayout struct {
	name  string
	body  path
	elems []elem
}

func btnC(l string, x, y, r float32, text bool) elem {
	return elem{kind: kBtn, l: l, x: x, y: y, r: r, text: text}
}

func btnR(l string, x, y, w, h, rx float32, text bool) elem {
	return elem{kind: kBtn, l: l, x: x, y: y, w: w, h: h, rx: rx, text: text}
}

func trigger(l string, x, y, w, h float32) elem {
	return elem{kind: kTrigger, l: l, x: x, y: y, w: w, h: h}
}

func stick(right bool, x, y, r, travel float32) elem {
	l := "l3"
	if right {
		l = "r3"
	}
	return elem{kind: kStick, l: l, right: right, x: x, y: y, r: r, travel: travel}
}

func dpad(x, y, s float32) elem { return elem{kind: kDpad, x: x, y: y, w: s} }

func deco(x, y, w, h, rx float32) elem { return elem{kind: kDeco, x: x, y: y, w: w, h: h, rx: rx} }

func diamond(cx, cy, d, r float32) []elem {
	return []elem{
		btnC("north", cx, cy-d, r, true), btnC("south", cx, cy+d, r, true),
		btnC("west", cx-d, cy, r, true), btnC("east", cx+d, cy, r, true),
	}
}

func join(lists ...[]elem) (out []elem) {
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}

func with(e elem, f func(*elem)) elem { f(&e); return e }

var layoutOrder = []string{"xbox", "playstation", "playstation4", "switch", "ipega", "wii", "gamecube", "steam", "arcade", "generic"}

var layouts = func() map[string]*padLayout {
	// Positions taken from a photo of the Series X|S controller.
	xbox := svg("M200 34.7C176.6 34.7 146.4 35.4 126.3 38.7C109.5 41.4 99.5 44.8 94.1 53.1C81.1 76.6 69.3 108.4 61.3 135.2C54.3 158.7 49.9 178.8 49.9 195.5C49.9 219 60 236.4 77.4 236.4C92.1 236.4 99.5 220.3 121.3 193.8C129.6 183.8 138 176.4 153.1 176.4L246.9 176.4C262 176.4 270.4 183.8 278.7 193.8C300.5 220.3 307.9 236.4 322.6 236.4C340 236.4 350.1 219 350.1 195.5C350.1 178.8 345.7 158.7 338.7 135.2C330.7 108.4 318.9 76.6 305.9 53.1C300.5 44.8 290.5 41.4 273.7 38.7C253.6 35.4 223.4 34.7 200 34.7z")
	bumper := func(l string, x, y float32, d string) elem {
		return elem{kind: kBtn, l: l, x: x, y: y, shape: svg(d), back: true, text: true}
	}
	psDiamond := func(cx, cy, d, r float32) []elem {
		ps := diamond(cx, cy, d, r)
		for i, c := range []string{"#4fd8b8", "#8fb4ff", "#f29ad8", "#ff7a8a"} {
			ps[i].labelColor = c
		}
		return ps
	}
	filled := func(e elem, c string) elem { e.fill = c; return e }
	return map[string]*padLayout{
		"xbox": {"Xbox", xbox, join([]elem{
			trigger("l2", 98, 3, 56, 12), trigger("r2", 246, 3, 56, 12),
			bumper("l1", 126, 28, "M92 54C92 36 104 18 124 18L140 18C150 18 157 24 159 34L159 46z"),
			bumper("r1", 274, 28, "M308 54C308 36 296 18 276 18L260 18C250 18 243 24 241 34L241 46z"),
			stick(false, 122.9, 85.6, 19.5, 12), stick(true, 240.2, 130.8, 19.5, 12),
			deco(136.5, 111, 48, 48, 24), dpad(160.5, 135, 13.5),
		}, diamond(277.7, 86.6, 20.4, 10.6), []elem{
			btnC("select", 178, 85.6, 7, false), btnC("start", 222, 85.6, 7, false), btnC("home", 200, 55.8, 11, false),
			deco(191.5, 97.5, 17, 10, 5), // share button, which Windows does not report
		})},
		// The DualSense, by eye: no photo to measure. The darker middle is part of its look.
		"playstation": {"PlayStation 5", svg("M200 38C180 38 160 37.5 140 37C128 36.5 122 33 108 33C92 33 83 38 77 50C64 76 53 112 47 146C42 176 41 198 47 214C54 233 72 240 84 234C98 226 105 204 115 186C121 175 128 171 141 171L259 171C272 171 279 175 285 186C295 204 302 226 316 234C328 240 346 233 353 214C359 198 358 176 353 146C347 112 336 76 323 50C317 38 308 33 292 33C278 33 272 36.5 260 37C240 37.5 220 38 200 38z"), join([]elem{
			trigger("l2", 80, 3, 52, 12),
			trigger("r2", 268, 3, 52, 12),
			bumper("l1", 105, 27, "M80 52C80 27 89 17 104 17L118 17C125 17 130 22 130 30L130 46z"),
			bumper("r1", 295, 27, "M320 52C320 27 311 17 296 17L282 17C275 17 270 22 270 30L270 46z"),
			{kind: kDeco, shape: svg("M147 97L253 97C266 104 281 118 280 140C279 158 270 170 259 171L141 171C130 170 121 158 120 140C119 118 134 104 147 97z")},
			{kind: kDeco, shape: svg("M150 42L250 42C254 42 256 44 255.5 48L251 87C250.5 91 248 93 244 93L156 93C152 93 149.5 91 149 87L144.5 48C144 44 146 42 150 42z")},
			dpad(99, 86, 15.5),
		}, psDiamond(301, 86, 22, 11), []elem{
			btnR("select", 131, 48, 7, 15, 3.5, false),
			btnR("start", 262, 48, 7, 15, 3.5, false),
			stick(false, 151, 136, 20, 12),
			stick(true, 249, 136, 20, 12),
			btnC("home", 200, 130, 8, false),
			deco(192, 145, 16, 5, 2.5),
		})},
		// From a photo of the DualShock 4.
		"playstation4": {"PlayStation 4", svg("M200 42.1C182 42.1 153 42.1 132.7 42.1C125.5 42.1 124 35.5 116.8 34.9C103.7 33.7 87.8 33.7 76.2 40.1C68.3 53.1 62.5 72 55 106.8C48.6 138.7 43.4 167.7 43.4 190.9C43.4 219.9 57.3 235 77.6 235C99.4 235 108.1 217 114.7 190.9C118.8 173.5 121.7 158.4 131.3 158.4C135 158.4 135.6 160.4 138.5 161.9C145.8 164.2 155.9 163.6 163.2 159.6C167.5 157 170.4 156.4 176.2 156.4L223.8 156.4C229.6 156.4 232.5 157 236.8 159.6C244.1 163.6 254.2 164.2 261.5 161.9C264.4 160.4 265 158.4 268.7 158.4C278.3 158.4 281.2 173.5 285.3 190.9C291.9 217 300.6 235 322.4 235C342.7 235 356.6 219.9 356.6 190.9C356.6 167.7 351.4 138.7 345 106.8C337.5 72 331.7 53.1 323.8 40.1C312.2 33.7 296.3 33.7 283.2 34.9C276 35.5 274.5 42.1 267.3 42.1C247 42.1 218 42.1 200 42.1z"), join([]elem{
			trigger("l2", 80, 3, 52, 12),
			trigger("r2", 268, 3, 52, 12),
			bumper("l1", 105, 28, "M80 50C80 28 89 18 104 18L118 18C125 18 130 23 130 31L130 46z"),
			bumper("r1", 295, 28, "M320 50C320 28 311 18 296 18L282 18C275 18 270 23 270 31L270 46z"),
			deco(146.5, 42, 107, 51, 5),
			dpad(100.5, 71, 15.5),
		}, psDiamond(299.5, 71, 21, 10.6), []elem{
			btnR("select", 131.5, 45.5, 9, 17, 4, false),
			btnR("start", 259.5, 45.5, 9, 17, 4, false),
			stick(false, 148.7, 128.5, 20, 12),
			stick(true, 251.3, 128.5, 20, 12),
			btnC("home", 200, 128.5, 8, false),
		})},
		// From a photo of the Switch Pro Controller.
		"switch": {"Switch Pro", svg("M200 37.8C172.5 37.8 150.5 37.2 123 39.1C101 41 84.5 48.8 76.2 59.8C70.8 76.2 62.5 114.8 54.2 161.5C51.5 180.8 50.1 191.8 50.1 205.5C50.1 227.5 63.9 238 78.4 238C94.1 238 101 223.4 109.2 206.9C117.5 189 120.2 176.1 132.6 176.1L267.4 176.1C279.8 176.1 282.5 189 290.8 206.9C299 223.4 305.9 238 321.6 238C336.1 238 349.9 227.5 349.9 205.5C349.9 191.8 348.5 180.8 345.8 161.5C337.5 114.8 329.2 76.2 323.8 59.8C315.5 48.8 299 41 277 39.1C249.5 37.2 227.5 37.8 200 37.8z"), join([]elem{
			trigger("l2", 92, 3, 58, 12),
			trigger("r2", 250, 3, 58, 12),
			bumper("l1", 121, 28, "M86 56C86 28 95 18 110 18L144 18C151 18 156 23 156 31L156 46z"),
			bumper("r1", 279, 28, "M314 56C314 28 305 18 290 18L256 18C249 18 244 23 244 31L244 46z"),
			stick(false, 116.9, 91.9, 20.5, 12),
			stick(true, 239.3, 133.2, 20.5, 12),
			dpad(153.5, 133.7, 14.5),
		}, diamond(279.2, 91.9, 21.5, 10.8), []elem{
			btnC("select", 162.9, 69.1, 7, true),
			btnC("start", 237.1, 69.1, 7, true),
			btnC("home", 221.2, 91.9, 8, false),
			deco(172.8, 85.9, 12, 12, 3),
		})},
		// From a photo of the iPega SW023.
		"ipega": {"iPega SW023", svg("M200 39.1C188.4 39.1 177.4 38.9 165.3 38.3C152.7 36.6 138.9 36.6 125.2 37.8C100.4 40.5 81.2 62.5 70.2 87.2C56.4 117.5 50.4 147.8 50.4 175.2C50.4 216.5 60.6 238 79.8 238C100.4 238 111.4 208.3 127.9 190.4C136.2 180.8 141.7 177.7 155.4 177.7L244.6 177.7C258.3 177.7 263.8 180.8 272.1 190.4C288.6 208.3 299.6 238 320.2 238C339.4 238 349.6 216.5 349.6 175.2C349.6 147.8 343.6 117.5 329.8 87.2C318.8 62.5 299.6 40.5 274.8 37.8C261.1 36.6 247.3 36.6 234.7 38.3C222.6 38.9 211.6 39.1 200 39.1z"), join([]elem{
			trigger("l2", 94, 3, 54, 12),
			trigger("r2", 252, 3, 54, 12),
			bumper("l1", 120, 29, "M90 62C90 29 99 19 114 19L138 19C145 19 150 24 150 32L150 44z"),
			bumper("r1", 280, 29, "M310 62C310 29 301 19 286 19L262 19C255 19 250 24 250 32L250 44z"),
			{kind: kDeco, shape: svg("M165.3 38.6L181.6 55.9L218.4 55.9L234.7 38.6z")},
			stick(false, 115.6, 85.1, 19, 12),
			stick(true, 238.8, 130.7, 19, 12),
			dpad(161, 133.5, 15.5),
		}, diamond(283.3, 86.2, 20.3, 10.4), []elem{
			btnC("select", 161.5, 68.8, 7, true),
			btnC("start", 237.1, 68.8, 7, true),
			deco(173.2, 86.6, 14, 14, 7),
			btnC("home", 219, 93.3, 7, false),
			deco(192, 147.5, 16, 16, 8),
		})},
		// From a photo of the Wii Remote, turned to how it is held sideways.
		"wii": {"Wii Remote (deitado)", rrect(18, 86, 364, 88, 9), []elem{
			deco(27.4, 149, 10, 10, 5),
			dpad(74.5, 130, 15.3),
			btnC("north", 130, 130, 14.4, true),
			btnC("select", 189.5, 155, 7.5, true),
			btnC("home", 189.5, 130, 7.5, false),
			btnC("start", 189.5, 105, 7.5, true),
			deco(213, 119, 38, 22, 4),
			btnC("south", 285.3, 130, 11.5, true),
			btnC("east", 317, 130, 11.5, true),
			deco(343, 102.5, 5, 5, 1),
			deco(343, 119.2, 5, 5, 1),
			deco(343, 135.8, 5, 5, 1),
			deco(343, 152.5, 5, 5, 1),
			// B is the trigger underneath; drawn below the remote.
			btnR("west", 108, 188, 44, 20, 8, true),
			{kind: kText, x: 130, y: 222, label: "gatilho (atrás)", labelSize: 9},
		}},
		// From a photo of the GameCube controller.
		"gamecube": {"GameCube", svg("M200 33C175 33 151.2 38.9 132.2 47.2C103.6 47.2 72.7 65.1 72.7 96C72.7 115.1 67.4 165 67.4 193.6C67.4 224.5 75.1 238.1 84.6 238.1C101.2 238.1 107.2 207.9 111.9 179.3C113.6 165 116 157.9 119.1 155.5C125 162.7 128.6 174.6 134.6 180.5C146.4 191.2 167.9 191.2 179.8 180.5C194.1 167.4 192.9 148.4 179.8 131.7C173.8 123.4 169.1 122.2 172.6 119.3C179.8 116.2 189.3 115.5 200 115.5C210.7 115.5 220.2 116.2 227.4 119.3C230.9 122.2 226.2 123.4 220.2 131.7C207.1 148.4 205.9 167.4 220.2 180.5C232.1 191.2 253.6 191.2 265.4 180.5C271.4 174.6 275 162.7 280.9 155.5C284 157.9 286.4 165 288.1 179.3C292.8 207.9 298.8 238.1 315.4 238.1C324.9 238.1 332.6 224.5 332.6 193.6C332.6 165 327.3 115.1 327.3 96C327.3 65.1 296.4 47.2 267.8 47.2C248.8 38.9 225 33 200 33z"), []elem{
			trigger("l2", 84, 8, 60, 13),
			trigger("r2", 256, 8, 60, 13),
			bumper("r1", 287, 36, "M316 66C316 35 307 25 292 25L272 25C265 25 260 30 260 38L260 48z"),
			stick(false, 119.1, 96, 21, 12),
			btnC("start", 200, 98.9, 6.5, false),
			filled(btnC("south", 281.4, 96, 16, true), "#3ecf8e"),
			filled(btnC("west", 251.4, 110.8, 10.3, true), "#ff6b6b"),
			btnR("east", 304.5, 75, 14, 31, 7, true),
			btnR("north", 259, 62, 29, 13, 6, true),
			dpad(156, 153.9, 12),
			with(stick(true, 243.6, 154.3, 19, 10), func(e *elem) { e.dot, e.label = "#f5c524", "C" }),
		}},
		"steam": {"Steam Deck", rrect(6, 50, 388, 152, 24), join([]elem{
			trigger("l2", 24, 10, 72, 12), trigger("r2", 304, 10, 72, 12),
			btnR("l1", 24, 28, 72, 14, 6, true), btnR("r1", 304, 28, 72, 14, 6, true),
			{kind: kScreen, x: 112, y: 62, w: 176, h: 104, rx: 6},
			dpad(50, 92, 14), stick(false, 76, 140, 18, 10),
		}, diamond(350, 92, 18, 9), []elem{
			stick(true, 324, 140, 18, 10), deco(120, 174, 44, 22, 5), deco(236, 174, 44, 22, 5),
			btnR("select", 26, 58, 14, 9, 3, false), btnR("start", 360, 58, 14, 9, 3, false), btnR("home", 26, 176, 20, 12, 4, false),
		})},
		// From a photo of a GameSir controller.
		"generic": {"Genérico", svg("M200 37.1C169.5 37.1 155.9 37.1 139.6 37.4C117.9 38.5 101.5 40.4 93.9 48C84.7 57.5 78.4 69.7 73 86.1C63.5 116 52.6 154.1 49.3 181.3C46.6 208.5 55.3 237.6 77.1 237.6C92 237.6 98.8 222.1 109.7 203C126 175.8 131.5 165.8 150.5 165.8L249.5 165.8C268.5 165.8 274 175.8 290.3 203C301.2 222.1 308 237.6 322.9 237.6C344.7 237.6 353.4 208.5 350.7 181.3C347.4 154.1 336.5 116 327 86.1C321.6 69.7 315.3 57.5 306.1 48C298.5 40.4 282.1 38.5 260.4 37.4C244.1 37.1 230.5 37.1 200 37.1z"), join([]elem{
			trigger("l2", 98, 3, 54, 12),
			trigger("r2", 248, 3, 54, 12),
			bumper("l1", 121.5, 28, "M97 54C97 28 106 18 121 18L134 18C141 18 146 23 146 31L146 46z"),
			bumper("r1", 278.5, 28, "M303 54C303 28 294 18 279 18L266 18C259 18 254 23 254 31L254 46z"),
			stick(false, 119.2, 79.3, 20, 12),
			stick(true, 239.7, 116.8, 20, 12),
			dpad(160.8, 116.8, 15),
		}, diamond(279.7, 81.5, 19.5, 10.2), []elem{
			btnR("select", 166.4, 50.3, 8, 15, 4, false),
			btnR("start", 225.6, 50.3, 8, 15, 4, false),
			btnC("home", 200, 52, 9, false),
			deco(191.5, 66.5, 17, 8, 4),
			deco(191.5, 130.5, 17, 8, 4),
		})},
		"arcade": {"Arcade", rrect(8, 46, 384, 170, 16), []elem{
			btnC("home", 300, 64, 6, false), btnR("select", 322, 59, 18, 10, 4, false), btnR("start", 348, 59, 18, 10, 4, false),
			// Ball-top lever: follows the d-pad (digital sticks) and the left stick.
			with(stick(false, 96, 134, 40, 24), func(e *elem) { e.hat, e.ball = true, true }),
			// Vewlix: top row 1-4 slightly arched, bottom row 5-8 offset left.
			btnC("west", 196, 112, 15, true), btnC("north", 236, 102, 15, true), btnC("r1", 276, 102, 15, true), btnC("l1", 316, 108, 15, true),
			btnC("south", 190, 156, 15, true), btnC("east", 230, 146, 15, true), btnC("r2", 270, 146, 15, true), btnC("l2", 310, 152, 15, true),
		}},
	}
}()

// ---- colors -----------------------------------------------------------------

func hex(s string) color.NRGBA {
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return color.NRGBA{R: 139, G: 147, B: 165, A: 255}
	}
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
}

func alpha(c color.NRGBA, a float32) color.NRGBA { c.A = uint8(float32(c.A) * a); return c }

// mix returns a*t + b*(1-t).
func mix(a, b color.NRGBA, t float32) color.NRGBA {
	f := func(x, y uint8) uint8 { return uint8(float32(x)*t + float32(y)*(1-t) + .5) }
	return color.NRGBA{R: f(a.R, b.R), G: f(a.G, b.G), B: f(a.B, b.B), A: f(a.A, b.A)}
}

var (
	cBg         = hex("#111318")
	cPanel      = hex("#181b22")
	cCard       = hex("#1e222b")
	cLine       = hex("#2b303b")
	cText       = hex("#e6e8ee")
	cMuted      = hex("#8b93a5")
	cAccent     = hex("#5b8cff")
	cAccentSoft = mix(cAccent, cPanel, .16)
	cOk         = hex("#3ecf8e")
	cWarn       = hex("#f5a524")
	cErr        = hex("#ff6b6b")
	cDark       = hex("#0b0d10")
	cWhite      = hex("#ffffff")
	cKey        = hex("#353b48")
)

var platformColor = map[string]string{
	"xbox": "#3ecf5a", "playstation": "#4f7cff", "switch": "#ff5a5a", "wii": "#9aa6b8",
	"gamecube": "#8f6bff", "steam": "#66c0f4", "arcade": "#f5a524", "generic": "#8b93a5",
}

// colorHex is the color the user chose for a controller, or its platform's.
func colorHex(p profiles.Profile) string {
	if p.Color != "" {
		return p.Color
	}
	if c := platformColor[p.Platform]; c != "" {
		return c
	}
	return platformColor["generic"]
}

func colorOf(p profiles.Profile) color.NRGBA { return hex(colorHex(p)) }

// ---- profiles ---------------------------------------------------------------

func platformOf(id string) devices.PlatformInfo {
	for _, p := range devices.Platforms {
		if string(p.ID) == id {
			return p
		}
	}
	return devices.Platforms[len(devices.Platforms)-1]
}

// dualShock4 has the product ids of the PlayStation 4 controllers and of their
// USB adapter; the others are drawn as a DualSense.
var dualShock4 = map[string]bool{"05C4": true, "09CC": true, "0BA0": true}

func layoutOf(p profiles.Profile) *padLayout {
	platform := p.Platform
	if platform == "playstation" && p.VID == "054C" && dualShock4[p.PID] {
		platform = "playstation4"
	}
	for _, id := range []string{p.Layout, platform} {
		if l := layouts[id]; l != nil {
			return l
		}
	}
	return layouts["generic"]
}

// drawn tells which logical buttons a layout shows.
func (l *padLayout) drawn() map[string]bool {
	set := map[string]bool{}
	for _, e := range l.elems {
		if e.kind == kDpad {
			set["dpad_up"], set["dpad_down"], set["dpad_left"], set["dpad_right"] = true, true, true, true
		} else if e.l != "" {
			set[e.l] = true
		}
	}
	return set
}

func displayName(d core.DeviceView) string {
	if d.Profile.Alias != "" {
		return d.Profile.Alias
	}
	return d.Name
}

func profileName(p profiles.Profile) string {
	for _, s := range []string{p.Alias, p.Name} {
		if s != "" {
			return s
		}
	}
	return p.Key
}

var xinputDefault = map[string]string{
	"xi:a": "south", "xi:b": "east", "xi:x": "west", "xi:y": "north",
	"xi:lb": "l1", "xi:rb": "r1", "xi:back": "select", "xi:start": "start",
	"xi:ls": "l3", "xi:rs": "r3",
}

// Common DirectInput layout of DualShock 4 / DualSense over HID.
var playstationDefault = map[string]string{
	"btn:1": "west", "btn:2": "south", "btn:3": "east", "btn:4": "north",
	"btn:5": "l1", "btn:6": "r1", "btn:7": "l2", "btn:8": "r2",
	"btn:9": "select", "btn:10": "start", "btn:11": "l3", "btn:12": "r3", "btn:13": "home",
}

func defaultMap(d core.DeviceView) map[string]string {
	switch {
	case d.API == devices.APIXInput:
		return maps.Clone(xinputDefault)
	case d.Platform == devices.PlatformPlayStation:
		return maps.Clone(playstationDefault)
	}
	return map[string]string{}
}

// mapOf is the saved map, or the usual one for this kind of controller.
func mapOf(d core.DeviceView) map[string]string {
	if len(d.Profile.ButtonMap) > 0 {
		return d.Profile.ButtonMap
	}
	return defaultMap(d)
}

// ---- live state -------------------------------------------------------------

var idle = tester.State{Hat: -1}

var hatDirs = map[int][]string{
	0: {"dpad_up"}, 45: {"dpad_up", "dpad_right"}, 90: {"dpad_right"}, 135: {"dpad_down", "dpad_right"},
	180: {"dpad_down"}, 225: {"dpad_down", "dpad_left"}, 270: {"dpad_left"}, 315: {"dpad_up", "dpad_left"},
}

// padState is a reading translated to what a drawing shows.
type padState struct {
	on     map[string]bool
	trig   map[string]float64 // 0 to 1
	sticks [2]f32.Point       // -1 to 1
	hat    f32.Point
}

func deadzone(v, dz float64) float64 {
	if math.Abs(v) < dz {
		return 0
	}
	return math.Copysign((math.Abs(v)-dz)/(1-dz), v)
}

func readPad(st tester.State, p profiles.Profile, buttons map[string]string) padState {
	s := padState{on: map[string]bool{}, trig: map[string]float64{}}
	// Names of the axes: left x, y; right x, y; left and right triggers.
	names, yUp := [6]string{"X", "Y", "Rx", "Ry", "Z", "Rz"}, 1.0
	_, xinput := st.Axes["LX"]
	_, z := st.Axes["Z"]
	_, rz := st.Axes["Rz"]
	if xinput {
		names, yUp = [6]string{"LX", "LY", "RX", "RY", "LT", "RT"}, -1
	} else if z && rz {
		names = [6]string{"X", "Y", "Z", "Rz", "Rx", "Ry"}
	}
	for _, b := range st.Buttons {
		if l := buttons[b]; l != "" {
			s.on[l] = true
		}
	}
	for _, l := range hatDirs[st.Hat] {
		s.on[l] = true
		switch l {
		case "dpad_up":
			s.hat.Y = -1
		case "dpad_down":
			s.hat.Y = 1
		case "dpad_left":
			s.hat.X = -1
		case "dpad_right":
			s.hat.X = 1
		}
	}
	if s.hat.X != 0 && s.hat.Y != 0 {
		s.hat = s.hat.Mul(math.Sqrt2 / 2)
	}
	// Analog triggers count as pressed past half travel (arcade layouts draw them as buttons).
	for i, l := range []string{"l2", "r2"} {
		if v, ok := st.Axes[names[4+i]]; ok {
			s.trig[l] = (v + 1) / 2
			if v > 0 {
				s.on[l] = true
			}
		}
	}
	if p.InvertY {
		yUp = -yUp
	}
	for i := range s.sticks {
		s.sticks[i] = f32.Pt(float32(deadzone(st.Axes[names[2*i]], p.Deadzone)),
			float32(deadzone(st.Axes[names[2*i+1]], p.Deadzone)*yUp))
	}
	return s
}

// ---- drawing ----------------------------------------------------------------

// drawPad paints a controller. mapping is the logical button being mapped.
func drawPad(c canvas, p profiles.Profile, st padState, colored bool, mapping string) {
	l, faces := layoutOf(p), platformOf(p.Platform).Faces
	bodyFill, bodyLine := hex("#262b36"), cLine
	onLine, onWidth := hex("#9db8ff"), float32(1)
	if colored {
		bodyLine = colorOf(p)
		bodyFill = mix(bodyLine, hex("#1b1f27"), .7)
		onLine, onWidth = cWhite, 2 // the accent color could get lost on a similar body
	}
	key := func(shape path, logical, fill string) {
		f, line, width := cKey, hex("#444b5a"), float32(1)
		if fill != "" {
			f = hex(fill)
		}
		if st.on[logical] {
			f, line, width = cAccent, onLine, onWidth
		}
		if mapping != "" && mapping == logical {
			line, width = cWarn, 2.5
		}
		c.fill(shape, f)
		c.stroke(shape, width, line)
	}
	draw := func(e elem) {
		label := e.label
		if label == "" {
			label = faces[e.l]
		}
		labelColor := cText
		if e.labelColor != "" {
			labelColor = hex(e.labelColor)
		}
		switch e.kind {
		case kDeco, kScreen:
			f, w := hex("#1f242e"), float32(1)
			if e.kind == kScreen {
				f, w = hex("#0d0f13"), 2
			}
			shape := e.shape
			if shape == nil {
				shape = rrect(e.x, e.y, e.w, e.h, e.rx)
			}
			c.fill(shape, f)
			c.stroke(shape, w, hex("#3a4150"))
		case kText:
			c.text(e.label, e.x, e.y, e.labelSize, false, cMuted)
		case kTrigger:
			key(rrect(e.x, e.y, e.w, e.h, 4), e.l, "")
			if v := float32(st.trig[e.l]); v > 0 {
				c.fill(rrect(e.x, e.y, v*e.w, e.h, 4), cAccent)
			}
			c.text(label, e.x+e.w/2, e.y+e.h-3, 9, true, cText)
		case kDpad:
			s, h := e.w, e.w/2
			key(rrect(e.x-h, e.y-h-s, s, s, 3), "dpad_up", "")
			key(rrect(e.x-h, e.y+h, s, s, 3), "dpad_down", "")
			key(rrect(e.x-h-s, e.y-h, s, s, 3), "dpad_left", "")
			key(rrect(e.x+h, e.y-h, s, s, 3), "dpad_right", "")
			c.fill(rrect(e.x-h, e.y-h, s, s, 0), cKey)
		case kStick:
			ring := circle(e.x, e.y, e.r)
			line, width := hex("#444b5a"), float32(2)
			f := hex("#1b1f27")
			if st.on[e.l] {
				f, line, width = cAccent, cAccent, 3
			}
			if mapping != "" && mapping == e.l {
				line, width = cWarn, 2.5
			}
			c.fill(ring, f)
			c.stroke(ring, width, line)
			v := st.sticks[0]
			if e.right {
				v = st.sticks[1]
			}
			if e.hat && st.hat != (f32.Point{}) {
				v = st.hat
			}
			x, y := e.x+v.X*e.travel, e.y+v.Y*e.travel
			dot, r := hex("#5d6577"), e.r*.4
			if e.ball {
				dot, r = hex("#ff5a5a"), e.r*.42
				if x != e.x || y != e.y {
					var lever path
					lever.move(e.x, e.y)
					lever.line(x, y)
					c.stroke(lever, 6, cMuted)
				}
			}
			if e.dot != "" {
				dot = hex(e.dot)
			}
			c.fill(circle(x, y, r), dot)
			if e.label != "" {
				c.text(e.label, e.x, e.y+4, 11, true, cText)
			}
		case kBtn:
			if e.shape != nil {
				key(e.shape, e.l, e.fill)
				if e.text {
					c.text(label, e.x, e.y+4, 11, true, labelColor)
				}
			} else if e.r > 0 {
				key(circle(e.x, e.y, e.r), e.l, e.fill)
				if e.text {
					c.text(label, e.x, e.y+4, 11, true, labelColor)
				}
			} else {
				key(rrect(e.x, e.y, e.w, e.h, e.rx), e.l, e.fill)
				if e.text {
					c.text(label, e.x+e.w/2, e.y+e.h/2+4, 11, true, labelColor)
				}
			}
		}
	}
	for _, e := range l.elems {
		if e.back {
			draw(e)
		}
	}
	c.fill(l.body, bodyFill)
	c.stroke(l.body, 2, bodyLine)
	for _, e := range l.elems {
		if !e.back {
			draw(e)
		}
	}
}
