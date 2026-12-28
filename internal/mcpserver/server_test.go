//go:build windows

package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"gpm/internal/devices"
	"gpm/internal/profiles"
	"gpm/internal/tester"
)

var ds4 = devices.Device{ID: `\\?\hid#fake`, VID: "054C", PID: "09CC", Serial: "AA", Name: "DualShock 4",
	API: devices.APIHID, Platform: devices.PlatformPlayStation}

const ds4Key = "054C:09CC:aa"

func testServer(t *testing.T, list ...devices.Device) *Server {
	t.Helper()
	dir := t.TempDir()
	store, err := profiles.Open(filepath.Join(dir, "profiles.json"))
	if err != nil {
		t.Fatal(err)
	}
	s := newServer(store, "test")
	s.rescan = func() []devices.Device { return slices.Clone(list) }
	s.logDir = func() (string, error) { return filepath.Join(dir, "logs"), nil }
	t.Cleanup(s.Close)
	return s
}

func connect(t *testing.T, tr mcp.Transport) *mcp.ClientSession {
	t.Helper()
	c, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(context.Background(), tr, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func inMemory(t *testing.T, s *Server) *mcp.ClientSession {
	t.Helper()
	st, ct := mcp.NewInMemoryTransports()
	if _, err := s.mcp.Connect(context.Background(), st, nil); err != nil {
		t.Fatal(err)
	}
	return connect(t, ct)
}

// call returns the structured result, or the error text of a failed tool.
func call(t *testing.T, c *mcp.ClientSession, tool string, args map[string]any) (out map[string]any, toolErr string) {
	t.Helper()
	if args == nil {
		args = map[string]any{}
	}
	res, err := c.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	if res.IsError {
		return nil, res.Content[0].(*mcp.TextContent).Text
	}
	b, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out, ""
}

func TestProfileTools(t *testing.T) {
	s := testServer(t, ds4)
	c := inMemory(t, s)

	out, e := call(t, c, "list_devices", nil)
	if e != "" {
		t.Fatal(e)
	}
	d := out["devices"].([]any)[0].(map[string]any)
	if d["key"] != ds4Key || d["knownProfile"] != false || d["profile"].(map[string]any)["vid"] != "054C" || len(s.store.List()) != 0 {
		t.Fatalf("listing must describe the device and save nothing: %v", d)
	}

	if _, e = call(t, c, "update_profile", map[string]any{"key": ds4Key, "alias": "sofá",
		"buttonMap": map[string]string{"btn:2": "south"}}); e != "" {
		t.Fatal(e)
	}
	if _, e = call(t, c, "update_profile", map[string]any{"key": ds4Key, "deadzone": 0.2}); e != "" {
		t.Fatal(e)
	}
	p, ok := s.store.Get(ds4Key)
	if !ok || p.Alias != "sofá" || p.Deadzone != 0.2 || p.ButtonMap["btn:2"] != "south" || p.VID != "054C" || p.Platform != "playstation" {
		t.Fatalf("saved: %+v", p)
	}

	for _, bad := range []map[string]any{
		{"key": "FFFF:FFFF", "alias": "x"},
		{"key": ds4Key, "deadzone": 0.9},
		{"key": ds4Key, "color": "red"},
		{"key": ds4Key, "platform": "atari"},
		{"key": ds4Key, "layout": "atari"},
		{"key": ds4Key, "buttonMap": map[string]string{"btn:1": "jump"}},
		{"key": ds4Key, "buttonMap": map[string]string{"one": "south"}},
	} {
		if _, e := call(t, c, "update_profile", bad); e == "" {
			t.Errorf("accepted %v", bad)
		}
	}
	if q, _ := s.store.Get(ds4Key); q.Alias != p.Alias || q.Deadzone != p.Deadzone || len(s.store.List()) != 1 {
		t.Fatalf("rejected edits changed something: %+v", s.store.List())
	}

	if _, e = call(t, c, "forget_profile", map[string]any{"key": ds4Key}); e != "" {
		t.Fatal(e)
	}
	if _, e = call(t, c, "forget_profile", map[string]any{"key": ds4Key}); e == "" {
		t.Fatal("forgot a profile that does not exist")
	}
}

func TestShareTools(t *testing.T) {
	s := testServer(t, ds4)
	c := inMemory(t, s)
	if _, e := call(t, c, "update_profile", map[string]any{"key": ds4Key, "alias": "sofá", "deadzone": 0.2,
		"buttonMap": map[string]string{"btn:2": "south"}}); e != "" {
		t.Fatal(e)
	}
	out, e := call(t, c, "export_profile", map[string]any{"key": ds4Key})
	if e != "" {
		t.Fatal(e)
	}
	link := out["link"].(string)

	// Another computer, where the controller has its own alias.
	other := ds4
	other.Serial = "BB"
	s2 := testServer(t, other)
	c2 := inMemory(t, s2)
	key := other.ProfileKey()
	if _, e = call(t, c2, "update_profile", map[string]any{"key": key, "alias": "meu"}); e != "" {
		t.Fatal(e)
	}
	if _, e = call(t, c2, "import_profile", map[string]any{"data": link, "key": key}); e != "" {
		t.Fatal(e)
	}
	if p, _ := s2.store.Get(key); p.Alias != "meu" || p.Deadzone != 0.2 || p.ButtonMap["btn:2"] != "south" || p.Serial != "BB" {
		t.Fatalf("%+v", p)
	}
	// Without a key it becomes the template of the model.
	if _, e = call(t, c2, "import_profile", map[string]any{"data": link}); e != "" {
		t.Fatal(e)
	}
	if p, ok := s2.store.Get("054C:09CC"); !ok || p.Serial != "" || p.Alias != "sofá" {
		t.Fatalf("%+v", p)
	}
	for _, bad := range []map[string]any{
		{"data": "oi"},
		{"data": link, "key": "FFFF:FFFF"},
		{"data": `{"gpm":1,"profile":{"vid":"054C","pid":"09CC","platform":"atari"}}`},
		{"data": `{"gpm":1,"profile":{"vid":"054C","pid":"09CC","deadzone":9}}`},
		{"data": `{"gpm":1,"profile":{"vid":"054C","pid":"09CC","buttonMap":{"<b>":"south"}}}`},
	} {
		if _, e := call(t, c2, "import_profile", bad); e == "" {
			t.Errorf("accepted %v", bad)
		}
	}
	if n := len(s2.store.List()); n != 2 {
		t.Fatalf("%d profiles", n)
	}
}

func TestSettingsAndRecordingTools(t *testing.T) {
	s := testServer(t)
	c := inMemory(t, s)

	out, e := call(t, c, "update_settings", map[string]any{"overlayInputs": false, "overlayCorner": "bottom-left"})
	if e != "" || out["overlayInputs"] != false || out["overlayCorner"] != "bottom-left" || out["popupOnChange"] != true {
		t.Fatal(out, e)
	}
	if _, e = call(t, c, "update_settings", map[string]any{"overlayCorner": "middle"}); e == "" {
		t.Fatal("accepted a bad corner")
	}

	if _, e = call(t, c, "stop_recording", nil); e == "" {
		t.Fatal("stopped nothing")
	}
	if _, e = call(t, c, "start_recording", nil); e != "" {
		t.Fatal(e)
	}
	if _, e = call(t, c, "start_recording", nil); e == "" {
		t.Fatal("started twice")
	}
	if out, e = call(t, c, "stop_recording", nil); e != "" || !strings.HasSuffix(out["logPath"].(string), ".csv") {
		t.Fatal(out, e)
	}
}

func TestPowerAndVibrateTools(t *testing.T) {
	generic := devices.Device{ID: "g", VID: "1949", PID: "0402", Name: "Ipega", API: devices.APIHID}
	s := testServer(t, generic)
	c := inMemory(t, s)
	out, e := call(t, c, "get_power", nil)
	if e != "" {
		t.Fatal(e)
	}
	p := out["controllers"].([]any)[0].(map[string]any)
	if p["key"] != "1949:0402" || p["battery"].(map[string]any)["known"] != false || p["canVibrate"] != false {
		t.Fatalf("%v", p)
	}
	if _, has := p["autoOffMinutes"]; has {
		t.Error("made up an auto-off time")
	}
	if _, has := p["idleSeconds"]; has {
		t.Error("made up an idle time")
	}
	if _, e = call(t, c, "vibrate", map[string]any{"device": "g"}); e == "" {
		t.Error("vibrated a controller that is not supported")
	}
}

func TestEveryToolIsListedWithHints(t *testing.T) {
	c := inMemory(t, testServer(t))
	res, err := c.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Tools) != 17 {
		t.Errorf("%d tools", len(res.Tools))
	}
	for _, tool := range res.Tools {
		if a := tool.Annotations; a == nil || (!a.ReadOnlyHint && a.DestructiveHint == nil) || tool.Description == "" {
			t.Errorf("%s lacks hints", tool.Name)
		}
	}
}

func TestFindDeviceAndSlot(t *testing.T) {
	x1 := devices.Device{ID: "a", VID: "045E", PID: "028E", API: devices.APIXInput}
	x2 := x1
	x2.ID = "b"
	list := []devices.Device{x2, ds4, x1}
	if _, err := findDevice(list, "045E:028E"); err == nil {
		t.Error("ambiguous key accepted")
	}
	if d, err := findDevice(list, "b"); err != nil || d.ID != "b" {
		t.Error(d, err)
	}
	connected := []bool{false, true, false, true}
	if slot, note, err := pickSlot(list, x2, nil, connected); slot != 3 || note == "" || err != nil {
		t.Error(slot, note, err)
	}
	zero := 0
	if _, _, err := pickSlot(list, x2, &zero, connected); err == nil {
		t.Error("empty slot accepted")
	}
	if _, _, err := pickSlot(list, x2, nil, []bool{true, false, false, false}); err == nil {
		t.Error("missing slot accepted")
	}
}

func TestReadingAccumulates(t *testing.T) {
	r := newReading()
	r.push(tester.State{Source: "hid", Buttons: []string{"btn:2"}, Hat: 0, Axes: map[string]float64{"X": -0.5}})
	r.push(tester.State{Source: "hid", Buttons: []string{"btn:2", "btn:1"}, Hat: -1, Axes: map[string]float64{"X": 0.5}})
	r.push(tester.State{Source: "xinput", Axes: map[string]float64{}}) // empty slot
	if !slices.Equal(r.res.Pressed, []string{"btn:2", "btn:1"}) || !slices.Equal(r.res.Hats, []int{0}) ||
		r.res.Axes["X"] != (axisRange{-0.5, 0.5}) || r.res.State.Source != "hid" {
		t.Fatalf("%+v", r.res)
	}
}

func TestHTTP(t *testing.T) {
	s := testServer(t, ds4)
	open := httptest.NewServer(s.HTTPHandler(""))
	defer open.Close()
	c := connect(t, &mcp.StreamableClientTransport{Endpoint: open.URL + Path})
	if out, e := call(t, c, "list_devices", nil); e != "" || len(out["devices"].([]any)) != 1 {
		t.Fatal(out, e)
	}
	c.Close()

	locked := httptest.NewServer(s.HTTPHandler("secret"))
	defer locked.Close()
	const body = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`
	status := func(url, host string, header ...string) int {
		req, _ := http.NewRequest("POST", url+Path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if host != "" {
			req.Host = host
		}
		for i := 0; i < len(header); i += 2 {
			req.Header.Set(header[i], header[i+1])
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	for name, tc := range map[string]struct{ got, want int }{
		"plain":         {status(open.URL, ""), 200},
		"other origin":  {status(open.URL, "", "Origin", "https://evil.example"), 403},
		"dns rebinding": {status(open.URL, "evil.example"), 403},
		"no token":      {status(locked.URL, ""), 401},
		"wrong token":   {status(locked.URL, "", "Authorization", "Bearer nope"), 401},
		"right token":   {status(locked.URL, "", "Authorization", "Bearer secret"), 200},
	} {
		if tc.got != tc.want {
			t.Errorf("%s: %d, want %d", name, tc.got, tc.want)
		}
	}
}

func TestCheckExposure(t *testing.T) {
	for addr, ok := range map[string]bool{"127.0.0.1:1": true, "localhost:1": true, "[::1]:1": true,
		":1": false, "0.0.0.0:1": false, "192.168.0.5:1": false} {
		if err := CheckExposure(addr, ""); (err == nil) != ok {
			t.Errorf("%s: %v", addr, err)
		}
		if err := CheckExposure(addr, "x"); err != nil {
			t.Errorf("%s with token: %v", addr, err)
		}
	}
}
