package main

import (
	"fmt"
	"image"
	"image/png"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"gpm/internal/devices"
	"gpm/internal/inputlog"
	"gpm/internal/profiles"
	"gpm/internal/tester"
)

// rig runs the interface without a window, with fake controllers and its own
// profiles. With GPM_SHOTS=folder it also saves what each screen looks like.
type rig struct {
	t      *testing.T
	u      *UI
	b      *Backend
	router input.Router
	ops    op.Ops
	size   image.Point
	now    time.Time
	scale  float32
}

var fakes = []devices.Device{
	{ID: "x", VID: "045E", PID: "0B13", Serial: "aa11", Name: "Xbox Series X|S Controller", Bus: "ble", API: "xinput", Platform: "xbox"},
	{ID: "p", VID: "054C", PID: "0CE6", Name: "DualSense", Bus: "usb", API: "hid", Platform: "playstation"},
}

func newRig(t *testing.T, list ...devices.Device) *rig {
	t.Helper()
	dir := t.TempDir()
	store, err := profiles.Open(filepath.Join(dir, "profiles.json"))
	if err != nil {
		t.Fatal(err)
	}
	b := newBackend(store)
	b.list = func() []devices.Device { return list }
	if err := store.Put(profiles.Profile{Key: "0F0D:0001", VID: "0F0D", PID: "0001", Name: "Arcade", Alias: "Arcade de Madeira",
		Platform: "arcade", LastSeen: time.Date(2026, 12, 28, 3, 15, 0, 0, time.UTC)}); err != nil {
		t.Fatal(err)
	}
	for _, d := range list {
		b.remember(d)
	}
	th, err := newTheme(levelLatin)
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, b: b, size: image.Pt(1080, 720), now: time.Now(), scale: 1}
	r.u = newUI(b, th, filepath.Join(dir, "look.json"))
	b.subscribe(r.u.onEvent)
	r.frame()
	return r
}

func (r *rig) frame() {
	for range 3 { // handlers run after a frame and show in the next one
		r.now = r.now.Add(20 * time.Millisecond)
		r.ops.Reset()
		gtx := layout.Context{Ops: &r.ops, Now: r.now, Source: r.router.Source(), Constraints: layout.Exact(r.size),
			Metric: unit.Metric{PxPerDp: r.scale, PxPerSp: r.scale}}
		r.u.Layout(gtx)
		r.router.Frame(&r.ops)
	}
}

// find returns a point over the nth text like that. The bounds of a text are
// larger than what is painted, except at the top left.
func (r *rig) find(text string, nth int) f32.Point {
	r.t.Helper()
	var all []string
	for _, n := range r.router.AppendSemantics(nil) {
		if l := n.Desc.Label; l != "" {
			all = append(all, l)
			if l == text {
				if nth == 0 {
					return f32.Pt(float32(n.Desc.Bounds.Min.X+4), float32(n.Desc.Bounds.Min.Y+8))
				}
				nth--
			}
		}
	}
	r.t.Fatalf("no %q on the screen, only %q", text, all)
	return f32.Point{}
}

func (r *rig) has(text string) bool {
	for _, n := range r.router.AppendSemantics(nil) {
		if strings.Contains(n.Desc.Label, text) {
			return true
		}
	}
	return false
}

func (r *rig) clickAt(p f32.Point) {
	r.router.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p},
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p})
	r.frame()
}

func (r *rig) click(text string) { r.t.Helper(); r.clickAt(r.find(text, 0)) }

func (r *rig) shot(name string) {
	r.t.Helper()
	dir := os.Getenv("GPM_SHOTS")
	if dir == "" {
		return
	}
	w, err := headless.NewWindow(r.size.X, r.size.Y)
	if err != nil {
		r.t.Fatal(err)
	}
	defer w.Release()
	if err := w.Frame(&r.ops); err != nil {
		r.t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: r.size})
	if err := w.Screenshot(img); err != nil {
		r.t.Fatal(err)
	}
	savePNG(r.t, filepath.Join(dir, name+".png"), img)
}

func savePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) press(id string, buttons []string, axes map[string]float64) {
	r.b.emit(evState{tester.State{DeviceID: id, Buttons: buttons, Axes: axes, Hat: 45}})
	r.frame()
}

func TestMosaic(t *testing.T) {
	r := newRig(t, fakes...)
	r.b.emit(evStatus{[]tester.Status{{DeviceID: "x", Running: true, Slot: 0}, {DeviceID: "p", Running: true, Slot: -1}}})
	r.press("x", []string{"xi:a", "xi:lb"}, map[string]float64{"LX": .8, "LY": .5, "RX": 0, "RY": 0, "LT": .4, "RT": -1})
	if !r.has("xi:a xi:lb") {
		t.Error("the pressed buttons are not shown")
	}
	r.shot("mosaic")
	r.click("Linha")
	if !r.u.look.Row {
		t.Error("not in a line")
	}
	r.shot("mosaic-row")
	r.click("Grade")
	r.click("Slot 1")
	r.shot("slot")
	r.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	r.frame()
	if r.u.openDrop != "" {
		t.Error("Esc did not close the list")
	}
}

func TestEmptyAndTopbar(t *testing.T) {
	r := newRig(t)
	r.u.look.NoSidebar = true
	if err := r.b.change(func(s *profiles.Settings) { s.CustomTitleBar = true }); err != nil {
		t.Fatal(err)
	}
	r.frame()
	r.shot("topbar")
	r.click("Meu controle não foi encontrado")
	if !r.u.help || !r.has("Conexão por USB") {
		t.Error("the help did not open at the right section")
	}
	r.shot("help")
	r.u.closePanel(nil)
	r.u.openHelp(false)
	r.frame()
	r.shot("help-top")
	r.click("← Todos os controles")
	if err := r.b.store.Delete("0F0D:0001"); err != nil {
		t.Fatal(err)
	}
	r.u.reload()
	r.frame()
	r.shot("empty")
}

func TestPanelEditAndSave(t *testing.T) {
	r := newRig(t, fakes...)
	r.click("Configurar") // the first tile is the DualSense
	if r.u.selected != "p" {
		t.Fatalf("opened %q", r.u.selected)
	}
	r.press("p", []string{"btn:2"}, map[string]float64{"X": -.4, "Y": .2, "Z": 0, "Rz": .9, "Rx": .3, "Ry": -1})
	r.shot("panel")

	// Remaps the first button (south), which had btn:2.
	r.clickAt(r.find("Mapear", 1)) // the word is also in the hint
	if r.u.mapping != "south" {
		t.Fatalf("mapping %q", r.u.mapping)
	}
	r.press("p", []string{"btn:2"}, nil) // still held: not a new press
	r.press("p", []string{"btn:2", "btn:9"}, nil)
	if got := r.u.draft.ButtonMap["btn:9"]; got != "south" || r.u.mapping != "" {
		t.Fatalf("btn:9 is %q, mapping %q", got, r.u.mapping)
	}
	if _, ok := r.u.draft.ButtonMap["btn:2"]; ok {
		t.Error("the old input is still mapped")
	}

	// Leaving asks about the changes.
	r.click("← Todos os controles")
	r.shot("confirm")
	r.click("Cancelar")
	if r.u.selected != "p" || !r.u.dirty {
		t.Fatal("cancelling lost the changes")
	}
	r.click("Salvar")
	if p, _ := r.b.store.Get("054C:0CE6"); p.ButtonMap["btn:9"] != "south" {
		t.Errorf("saved %v", p.ButtonMap)
	}
	r.click("Layout: automático")
	r.shot("dropdown")
	r.click("Layout: Arcade")
	if r.u.draft.Layout != "arcade" {
		t.Errorf("layout %q", r.u.draft.Layout)
	}
	r.press("p", nil, nil)
	r.shot("panel-arcade")
	r.size.X = 800
	r.frame()
	r.shot("panel-narrow")
}

func TestShareAndImport(t *testing.T) {
	r := newRig(t, fakes...)
	r.click("Configurar")
	r.click("Compartilhar")
	r.shot("share")
	r.click("Copiar código")
	_, code, ok := r.router.WriteClipboard()
	if !ok || !strings.HasPrefix(string(code), "GPM1.") {
		t.Fatalf("clipboard: %q", code)
	}
	r.click("Fechar")
	r.click("← Todos os controles")
	r.click("Importar perfil")
	r.click("Continuar")
	if !r.has("isto não é um perfil do GPM") {
		t.Error("accepted an empty text")
	}
	r.router.Queue(key.EditEvent{Text: string(code)})
	r.frame()
	r.shot("import")
	r.click("Continuar")
	r.shot("import-target")
	r.click("Importar")
	if !r.has("Perfil importado") {
		t.Error("not imported")
	}
}

func TestPreferences(t *testing.T) {
	r := newRig(t, fakes...)
	r.click("Preferências")
	r.click("Overlay na tela")
	if !r.b.store.Settings().Overlay {
		t.Error("the overlay is off")
	}
	r.click("No menu lateral")
	r.shot("prefs")
	r.click("Colorir o desenho dos controles")
	r.clickAt(f32.Pt(400, 400)) // outside closes it
	if r.u.prefs {
		t.Error("still open")
	}
	r.shot("plain")
	r.scale, r.size = 1.5, image.Pt(1620, 1080)
	r.frame()
	r.shot("dpi150")
}

func TestSummary(t *testing.T) {
	r := newRig(t, fakes...)
	r.b.emit(evSummary{inputlog.Summary{LogPath: `C:\x\log.csv`, Seconds: 12, Devices: []inputlog.DeviceSummary{{Name: "DualSense",
		Inputs:  []inputlog.InputStats{{Input: "btn:1", Label: "□", Presses: 3, MinMs: 40, MaxMs: 90}, {Input: "btn:2", Label: "✕", Presses: 9, Bounces: 2, MinMs: 4, MaxMs: 90}},
		Missing: []string{"btn:3", "btn:4"}}}}})
	r.frame()
	r.shot("summary")
}

func TestOverlayDrawing(t *testing.T) {
	r := newRig(t, fakes...)
	fonts, err := newOverlayFonts()
	if err != nil {
		t.Fatal(err)
	}
	s := overlayState{devices: r.b.devices(), live: map[string]tester.State{"x": {DeviceID: "x", Buttons: []string{"xi:a"}, Hat: -1}},
		off: map[string]bool{"p": true}, settings: r.b.settings(), warnings: 1, log: []inputlog.Event{
			{Device: "DualSense", Kind: "apertou", Input: "btn:2", Label: "✕"},
			{Device: "DualSense", Kind: "soltou", Input: "btn:2", Label: "✕", Ms: 6, Note: "toque curto demais"}}}
	s.settings.Debug = true
	img := image.NewRGBA(image.Rect(0, 0, overlayWidth*2, overlayHeight*2))
	for _, corner := range []string{"top-left", "bottom-right"} {
		s.settings.Corner = corner
		s.draw(img, fonts, 2, time.UnixMilli(0))
		top := img.RGBAAt(20, 60).A > 0
		if top != (corner == "top-left") {
			t.Errorf("%s: painted at the top left: %v", corner, top)
		}
		if dir := os.Getenv("GPM_SHOTS"); dir != "" {
			savePNG(t, filepath.Join(dir, "overlay-"+corner+".png"), img)
		}
	}
}

func BenchmarkOverlay(b *testing.B) {
	fonts, err := newOverlayFonts()
	if err != nil {
		b.Fatal(err)
	}
	s := overlayState{settings: Settings{Corner: "top-right", ColorDrawings: true}}
	img := image.NewRGBA(image.Rect(0, 0, overlayWidth, overlayHeight))
	for b.Loop() {
		s.draw(img, fonts, 1, time.Time{})
	}
}

// The fonts start small and grow with what has to be shown.
func TestFontLevels(t *testing.T) {
	r := newRig(t, fakes...)
	r.u.openHelp(false)
	r.frame()
	r.u.closePanel(nil)
	r.frame()
	if r.u.fonts != levelLatin {
		t.Fatal("the interface itself needs more than the first level")
	}
	f, err := newOverlayFonts()
	if err != nil {
		t.Fatal(err)
	}
	if f.split("DualSense ✕ △ ⚠ ção", true); f.level != levelLatin {
		t.Error("the overlay loaded more for nothing")
	}
	for _, c := range []struct {
		alias string
		want  fontLevel
	}{{"João", levelLatin}, {"Игрок ♥", levelCommon}, {"Jogador 🎮 مرحبا", levelWhole}} {
		before := r.u.th
		p := r.b.store.List()[0]
		p.Alias = c.alias
		if err := r.b.store.Put(p); err != nil {
			t.Fatal(err)
		}
		r.u.onEvent(evProfiles{})
		r.frame()
		if r.u.fonts != c.want || (r.u.th != before) != (c.want != levelLatin) {
			t.Errorf("%s: level %d, want %d", c.alias, r.u.fonts, c.want)
		}
		if f.split(c.alias, false); f.level != c.want {
			t.Errorf("%s: overlay at level %d, want %d", c.alias, f.level, c.want)
		}
		r.shot(fmt.Sprintf("fonts-%d", c.want))
	}
}

// Drawing the same screen again must not write its shapes again: Gio would
// compute them all in every frame.
func TestShapeCache(t *testing.T) {
	r := newRig(t, fakes...)
	r.frame()
	before := maps.Clone(shapes.m)
	r.frame()
	if len(before) == 0 || !maps.Equal(before, shapes.m) {
		t.Errorf("%d shapes became %d, or were written again", len(before), len(shapes.m))
	}
}
