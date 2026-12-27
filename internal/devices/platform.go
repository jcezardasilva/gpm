package devices

// Platform is the console family a controller belongs to.
type Platform string

const (
	PlatformXbox        Platform = "xbox"
	PlatformPlayStation Platform = "playstation"
	PlatformSwitch      Platform = "switch"
	PlatformWii         Platform = "wii"
	PlatformGameCube    Platform = "gamecube"
	PlatformSteam       Platform = "steam"
	PlatformArcade      Platform = "arcade"
	PlatformGeneric     Platform = "generic"
)

// PlatformInfo describes a platform and the labels of its face buttons.
type PlatformInfo struct {
	ID    Platform          `json:"id"`
	Name  string            `json:"name"`
	Faces map[string]string `json:"faces"` // logical button -> label shown to the user
}

// Platforms lists every platform the user can pick, in display order.
var Platforms = []PlatformInfo{
	{PlatformXbox, "Xbox", faces("A", "B", "X", "Y", "LB", "RB", "LT", "RT", "View", "Menu")},
	{PlatformPlayStation, "PlayStation", faces("✕", "○", "□", "△", "L1", "R1", "L2", "R2", "Share", "Options")},
	{PlatformSwitch, "Nintendo Switch", faces("B", "A", "Y", "X", "L", "R", "ZL", "ZR", "−", "+")},
	// Wii Remote held sideways: 1/2 are the main buttons, A on top, B underneath.
	{PlatformWii, "Nintendo Wii", faces("1", "2", "B", "A", "Z", "C", "ZL", "ZR", "−", "+")},
	{PlatformGameCube, "GameCube", faces("A", "X", "B", "Y", "—", "Z", "L", "R", "—", "Start")},
	{PlatformSteam, "Steam", faces("A", "B", "X", "Y", "L1", "R1", "L2", "R2", "View", "Menu")},
	// Arcade sticks: numbered by position (top row 1-4, bottom row 5-8, Vewlix order).
	{PlatformArcade, "Arcade", faces("5", "6", "1", "2", "4", "3", "8", "7", "Select", "Start")},
	{PlatformGeneric, "Genérico", faces("1", "2", "3", "4", "L1", "R1", "L2", "R2", "Select", "Start")},
}

// faces maps the neutral layout (south/east/west/north, shoulders, triggers, select/start).
func faces(s, e, w, n, l1, r1, l2, r2, sel, start string) map[string]string {
	return map[string]string{
		"south": s, "east": e, "west": w, "north": n,
		"l1": l1, "r1": r1, "l2": l2, "r2": r2, "select": sel, "start": start,
		"l3": "L3", "r3": "R3", "home": "Home", "dpad_up": "↑", "dpad_down": "↓",
		"dpad_left": "←", "dpad_right": "→",
	}
}

type model struct {
	platform Platform
	name     string
}

// knownModels maps "VID:PID" to a model. VIDs not listed fall back to vendorPlatform.
var knownModels = map[string]model{
	// Microsoft
	"045E:028E": {PlatformXbox, "Xbox 360 Controller"},
	"045E:0719": {PlatformXbox, "Xbox 360 Wireless Receiver"},
	"045E:02D1": {PlatformXbox, "Xbox One Controller"},
	"045E:02DD": {PlatformXbox, "Xbox One Controller (2015)"},
	"045E:02E3": {PlatformXbox, "Xbox Elite Controller"},
	"045E:02EA": {PlatformXbox, "Xbox One S Controller"},
	"045E:02FD": {PlatformXbox, "Xbox One S Controller (Bluetooth)"},
	"045E:0B00": {PlatformXbox, "Xbox Elite Series 2"},
	"045E:0B05": {PlatformXbox, "Xbox Elite Series 2 (Bluetooth)"},
	"045E:0B12": {PlatformXbox, "Xbox Series X|S Controller"},
	"045E:0B13": {PlatformXbox, "Xbox Series X|S Controller (Bluetooth)"},
	"045E:0B20": {PlatformXbox, "Xbox Series X|S Controller (BLE)"},
	"045E:0B22": {PlatformXbox, "Xbox Elite Series 2 (BLE)"},
	"045E:02E6": {PlatformXbox, "Xbox Wireless Adapter"},
	"045E:02FE": {PlatformXbox, "Xbox Wireless Adapter"},
	// Sony
	"054C:0268": {PlatformPlayStation, "DualShock 3"},
	"054C:05C4": {PlatformPlayStation, "DualShock 4"},
	"054C:09CC": {PlatformPlayStation, "DualShock 4 (v2)"},
	"054C:0BA0": {PlatformPlayStation, "DualShock 4 USB Adapter"},
	"054C:0CE6": {PlatformPlayStation, "DualSense"},
	"054C:0DF2": {PlatformPlayStation, "DualSense Edge"},
	// Nintendo
	"057E:2006": {PlatformSwitch, "Joy-Con (L)"},
	"057E:2007": {PlatformSwitch, "Joy-Con (R)"},
	"057E:2009": {PlatformSwitch, "Switch Pro Controller"},
	"057E:200E": {PlatformSwitch, "Joy-Con Charging Grip"},
	"057E:2017": {PlatformSwitch, "SNES Controller (NSO)"},
	"057E:0306": {PlatformWii, "Wii Remote"},
	"057E:0330": {PlatformWii, "Wii Remote Plus / Wii U Pro"},
	"057E:0337": {PlatformGameCube, "GameCube Adapter"},
	// Valve
	"28DE:1102": {PlatformSteam, "Steam Controller (USB)"},
	"28DE:1142": {PlatformSteam, "Steam Controller (Dongle)"},
	"28DE:1205": {PlatformSteam, "Steam Deck"},
	// Third parties
	"046D:C21D": {PlatformXbox, "Logitech F310 (XInput)"},
	"046D:C216": {PlatformGeneric, "Logitech F310 (DirectInput)"},
	"0F0D:00C1": {PlatformSwitch, "HORIPAD for Switch"},
	"0E6F:0180": {PlatformSwitch, "PDP Faceoff Wired (Switch)"},
	"24C6:543A": {PlatformXbox, "PowerA Xbox One Controller"},
	"20D6:A711": {PlatformSwitch, "PowerA Wired (Switch)"},
	"2DC8:3106": {PlatformXbox, "8BitDo (XInput)"},
	"2DC8:6012": {PlatformGeneric, "8BitDo (DirectInput)"},
}

var vendorPlatform = map[string]Platform{
	"045E": PlatformXbox,
	"054C": PlatformPlayStation,
	"057E": PlatformSwitch,
	"28DE": PlatformSteam,
}

// Identify returns the detected platform and model name for a VID/PID.
func Identify(vid, pid string, api API) (Platform, string) {
	if m, ok := knownModels[vid+":"+pid]; ok {
		return m.platform, m.name
	}
	if p, ok := vendorPlatform[vid]; ok {
		return p, ""
	}
	if api == APIXInput {
		return PlatformXbox, "" // XInput clones follow the Xbox layout
	}
	return PlatformGeneric, ""
}
