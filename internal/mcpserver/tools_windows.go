//go:build windows

package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"gpm/internal/core"
	"gpm/internal/devices"
	"gpm/internal/inputlog"
	"gpm/internal/profiles"
	"gpm/internal/share"
	"gpm/internal/tester"
)

const (
	defaultRead = 1000 * time.Millisecond
	maxRead     = 30 * time.Second
)

type noArgs struct{}

type deviceArgs struct {
	Device string `json:"device" jsonschema:"campo key (ou id) do controle conectado, obtido em list_devices"`
}

type devicesResult struct {
	Devices []core.DeviceView `json:"devices"`
}

type profilesResult struct {
	Profiles []profiles.Profile `json:"profiles"`
}

type platformsResult struct {
	Platforms []devices.PlatformInfo `json:"platforms"`
}

type updateProfileArgs struct {
	Key       string             `json:"key" jsonschema:"campo key do controle conectado ou de um perfil salvo"`
	Alias     *string            `json:"alias,omitempty" jsonschema:"apelido; vazio remove"`
	Platform  *string            `json:"platform,omitempty" jsonschema:"id de uma plataforma de list_platforms"`
	Layout    *string            `json:"layout,omitempty" jsonschema:"desenho usado na janela: id de uma plataforma, playstation4 ou ipega; vazio usa o padrão da plataforma"`
	Color     *string            `json:"color,omitempty" jsonschema:"cor no formato #rrggbb; vazio usa a cor da plataforma"`
	ButtonMap *map[string]string `json:"buttonMap,omitempty" jsonschema:"mapa completo, substitui o atual: entrada física (ex.: btn:1) para botão lógico (ex.: south)"`
	Deadzone  *float64           `json:"deadzone,omitempty" jsonschema:"zona morta dos analógicos, de 0 a 0.5"`
	InvertY   *bool              `json:"invertY,omitempty" jsonschema:"inverte o eixo vertical"`
}

type keyArgs struct {
	Key string `json:"key" jsonschema:"campo key do perfil, obtido em list_profiles"`
}

type forgetResult struct {
	Forgotten string `json:"forgotten"`
}

type exportResult struct {
	Link    string        `json:"link" jsonschema:"abre o perfil em qualquer aparelho; o perfil vai no próprio link"`
	Code    string        `json:"code" jsonschema:"aceito em Importar perfil no app e em import_profile"`
	Profile share.Profile `json:"profile" jsonschema:"o que está sendo compartilhado"`
}

type importArgs struct {
	Data string `json:"data" jsonschema:"link, código GPM1. ou conteúdo de um arquivo .gpm.json"`
	Key  string `json:"key,omitempty" jsonschema:"key do controle conectado ou perfil salvo que vai receber a configuração; vazio salva para o modelo de origem"`
}

type readArgs struct {
	Device     string `json:"device" jsonschema:"campo key (ou id) do controle conectado, obtido em list_devices"`
	DurationMs int    `json:"durationMs,omitempty" jsonschema:"por quanto tempo ler, em ms: padrão 1000, máximo 30000"`
	Slot       *int   `json:"slot,omitempty" jsonschema:"só para controles XInput: slot de 0 a 3; sem ele, é deduzido pela ordem"`
}

type powerResult struct {
	Controllers []powerInfo `json:"controllers"`
}

type powerInfo struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	core.Power
	Note string `json:"note,omitempty"`
}

type vibrateArgs struct {
	Device     string   `json:"device" jsonschema:"campo key (ou id) do controle conectado, obtido em list_devices"`
	Strong     *float64 `json:"strong,omitempty" jsonschema:"motor esquerdo, o forte: de 0 a 1, padrão 1"`
	Weak       *float64 `json:"weak,omitempty" jsonschema:"motor direito, o fraco: de 0 a 1, padrão 1"`
	DurationMs int      `json:"durationMs,omitempty" jsonschema:"duração em ms: padrão 1000, máximo 5000"`
	Slot       *int     `json:"slot,omitempty" jsonschema:"só para controles XInput: slot de 0 a 3; sem ele, é deduzido pela ordem"`
}

type vibrateResult struct {
	Done bool   `json:"done"`
	Note string `json:"note,omitempty"`
}

type axisRange struct {
	Min float64 `json:"min"`
	Max float64 `json:"max"`
}

type readResult struct {
	State   *tester.State        `json:"state,omitempty" jsonschema:"última leitura; ausente se o controle não enviou nada"`
	Pressed []string             `json:"pressed" jsonschema:"botões apertados em algum momento, na ordem em que apareceram"`
	Hats    []int                `json:"hats" jsonschema:"ângulos do direcional vistos, em graus (0 = cima)"`
	Axes    map[string]axisRange `json:"axes" jsonschema:"menor e maior valor de cada eixo, de -1 a 1"`
	Note    string               `json:"note,omitempty"`
}

type recordingResult struct {
	Devices []tester.Status `json:"devices" jsonschema:"situação da leitura de cada controle"`
}

type settingsResult struct {
	PopupOnChange bool   `json:"popupOnChange" jsonschema:"abre a janela ao conectar ou desconectar um controle"`
	Overlay       bool   `json:"overlay" jsonschema:"mostra os controles num canto da tela"`
	OverlayCorner string `json:"overlayCorner"`
	OverlayInputs bool   `json:"overlayInputs" jsonschema:"o overlay mostra os botões apertados"`
}

type updateSettingsArgs struct {
	PopupOnChange *bool   `json:"popupOnChange,omitempty" jsonschema:"abre a janela ao conectar ou desconectar um controle"`
	Overlay       *bool   `json:"overlay,omitempty" jsonschema:"mostra os controles num canto da tela"`
	OverlayCorner *string `json:"overlayCorner,omitempty" jsonschema:"top-left, top-right, bottom-left ou bottom-right"`
	OverlayInputs *bool   `json:"overlayInputs,omitempty" jsonschema:"o overlay mostra os botões apertados"`
}

type steamApplyResult struct {
	core.SteamResult
	Note string `json:"note"`
}

type kind int

const (
	readOnly kind = iota
	additive
	idempotent
	destructive
)

func add[In, Out any](s *Server, name, title, desc string, k kind, h func(context.Context, In) (Out, error)) {
	no, destroys := false, k == destructive
	ann := &mcp.ToolAnnotations{Title: title, ReadOnlyHint: k == readOnly, OpenWorldHint: &no,
		IdempotentHint: k == idempotent || k == destructive}
	if k != readOnly {
		ann.DestructiveHint = &destroys
	}
	mcp.AddTool(s.mcp, &mcp.Tool{Name: name, Title: title, Description: desc, Annotations: ann},
		func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
			// The tray app may have changed the file since the last call.
			if _, err := s.store.Reload(); err != nil {
				var zero Out
				return nil, zero, fmt.Errorf("lendo os perfis: %w", err)
			}
			out, err := h(ctx, in)
			return nil, out, err
		})
}

func (s *Server) addTools() {
	add(s, "list_devices", "Listar controles conectados",
		"Lista os controles conectados por USB ou Bluetooth, com plataforma detectada e perfil.", readOnly, s.listDevices)
	add(s, "list_profiles", "Listar perfis",
		"Lista os perfis salvos, inclusive de controles desconectados.", readOnly,
		func(context.Context, noArgs) (profilesResult, error) { return profilesResult{s.store.List()}, nil })
	add(s, "list_platforms", "Listar plataformas",
		"Lista as plataformas e, em faces, os botões lógicos aceitos no mapa (south, east…) com o rótulo de cada um.", readOnly,
		func(context.Context, noArgs) (platformsResult, error) { return platformsResult{devices.Platforms}, nil })
	add(s, "update_profile", "Editar perfil",
		"Altera o perfil de um controle e cria um se ele ainda não tiver. Só muda os campos enviados.", idempotent, s.updateProfile)
	add(s, "forget_profile", "Apagar perfil",
		"Apaga de vez o perfil salvo de um controle, com apelido e mapa de botões.", destructive, s.forgetProfile)
	add(s, "export_profile", "Exportar perfil",
		"Gera um link e um código com a configuração de um controle, para usar em outro computador ou mandar a alguém. "+
			"Não inclui o número de série.", readOnly, s.exportProfile)
	add(s, "import_profile", "Importar perfil",
		"Substitui a configuração de um controle pela de um perfil compartilhado; o apelido que ele já tiver é mantido. "+
			"O mapa só faz sentido em controles do mesmo modelo (vid e pid).", destructive,
		func(_ context.Context, in importArgs) (profiles.Profile, error) {
			return core.ImportProfile(s.store, s.rescan(), in.Key, in.Data)
		})
	add(s, "read_input", "Ler entrada ao vivo",
		"Lê um controle por um tempo e devolve os botões apertados e o movimento dos eixos. "+
			"Avise a pessoa para apertar os botões antes de chamar.", readOnly, s.readInput)
	add(s, "get_power", "Ver bateria",
		"Mostra a bateria dos controles conectados e, durante uma gravação, há quanto tempo cada um está parado. "+
			"autoOffMinutes é o valor usual do modelo, não algo que o controle informe.", readOnly, s.getPower)
	add(s, "vibrate", "Testar vibração",
		"Faz um controle vibrar por um tempo. Serve para testar cada motor ou para a pessoa achar qual controle é. "+
			"Só controles XInput, DualShock 4 e DualSense.", additive, s.vibrate)
	add(s, "start_recording", "Iniciar gravação de botões",
		"Começa a gravar num CSV os botões apertados em todos os controles, até stop_recording. Serve para achar defeitos.", additive, s.startRecording)
	add(s, "stop_recording", "Encerrar gravação de botões",
		"Encerra a gravação e devolve o resumo: toques, possível mau contato (bounces), toques curtos demais (short), "+
			"botões presos (held) e sem registro (missing).", additive, s.stopRecording)
	add(s, "get_settings", "Ver preferências", "Mostra as preferências do app GPM.", readOnly, s.getSettings)
	add(s, "update_settings", "Alterar preferências",
		"Altera as preferências do app GPM. Só muda os campos enviados. O app aplica na hora se estiver aberto; senão, ao abrir.",
		idempotent, s.updateSettings)
	add(s, "steam_status", "Situação da Steam", "Diz se a Steam está instalada e aberta.", readOnly,
		func(context.Context, noArgs) (core.SteamStatus, error) { return core.GetSteamStatus(), nil })
	add(s, "steam_preview", "Prever mapeamento na Steam",
		"Mostra, sem gravar, o mapeamento que steam_apply gravaria e o que a Steam tem hoje. Só para controles HID.", readOnly,
		func(_ context.Context, in deviceArgs) (core.SteamPreview, error) {
			d, err := s.device(in.Device)
			if err != nil {
				return core.SteamPreview{}, err
			}
			return core.PreviewSteam(s.store, d)
		})
	add(s, "steam_apply", "Gravar mapeamento na Steam",
		"Grava o mapa de botões salvo no config.vdf da Steam, com backup, no lugar do mapeamento atual desse controle. "+
			"Só vale depois de reiniciar a Steam.", destructive, s.steamApply)
}

func (s *Server) listDevices(context.Context, noArgs) (devicesResult, error) {
	list := s.rescan()
	slices.SortFunc(list, func(a, b devices.Device) int { return strings.Compare(a.Name+a.ID, b.Name+b.ID) })
	out := devicesResult{Devices: []core.DeviceView{}}
	for _, d := range list {
		out.Devices = append(out.Devices, core.View(s.store, d))
	}
	return out, nil
}

// device finds a connected controller by ID or profile key.
func (s *Server) device(ref string) (devices.Device, error) {
	return findDevice(s.rescan(), ref)
}

func findDevice(list []devices.Device, ref string) (devices.Device, error) {
	var found []devices.Device
	for _, d := range list {
		if d.ID == ref {
			return d, nil
		}
		if strings.EqualFold(d.ProfileKey(), ref) {
			found = append(found, d)
		}
	}
	switch len(found) {
	case 0:
		return devices.Device{}, fmt.Errorf("nenhum controle conectado com key ou id %q", ref)
	case 1:
		return found[0], nil
	}
	return devices.Device{}, fmt.Errorf("há %d controles iguais com a key %q: use o id", len(found), ref)
}

func (s *Server) updateProfile(_ context.Context, in updateProfileArgs) (profiles.Profile, error) {
	// Without a saved profile, the controller must be connected.
	key, model := in.Key, in.Key
	var dev *devices.Device
	for _, d := range s.rescan() {
		if strings.EqualFold(d.ProfileKey(), in.Key) || d.ID == in.Key {
			dev, key, model = &d, d.ProfileKey(), d.ModelKey()
			break
		}
	}
	return s.store.Update(key, model, func(p *profiles.Profile) error {
		if dev != nil {
			core.FillDevice(p, *dev)
			p.LastSeen = time.Now().UTC()
		} else if p.VID == "" { // not saved: Resolve gave an empty one
			return fmt.Errorf("nenhum controle conectado nem perfil salvo com a key %q", in.Key)
		}
		set(&p.Alias, in.Alias)
		set(&p.Platform, in.Platform)
		set(&p.Layout, in.Layout)
		set(&p.Color, in.Color)
		set(&p.ButtonMap, in.ButtonMap)
		set(&p.Deadzone, in.Deadzone)
		set(&p.InvertY, in.InvertY)
		return core.ValidateProfile(*p)
	})
}

func set[T any](dst, src *T) {
	if src != nil {
		*dst = *src
	}
}

func (s *Server) forgetProfile(_ context.Context, in keyArgs) (forgetResult, error) {
	if _, ok := s.store.Get(in.Key); !ok {
		return forgetResult{}, fmt.Errorf("não há perfil salvo com a key %q", in.Key)
	}
	return forgetResult{in.Key}, s.store.Delete(in.Key)
}

func (s *Server) exportProfile(_ context.Context, in keyArgs) (exportResult, error) {
	p, ok := s.store.Get(in.Key)
	if !ok {
		return exportResult{}, fmt.Errorf("não há perfil salvo com a key %q", in.Key)
	}
	sp := share.From(p)
	code, err := sp.Code()
	return exportResult{share.Link(code), code, sp}, err
}

// ---- live input ---------------------------------------------------------------

// reading accumulates what a controller sent. Safe for concurrent use.
type reading struct {
	mu  sync.Mutex
	res readResult
}

func newReading() *reading {
	return &reading{res: readResult{Pressed: []string{}, Hats: []int{}, Axes: map[string]axisRange{}}}
}

func (r *reading) push(st tester.State) {
	if st.Source == "xinput" && len(st.Axes) == 0 { // the slot is empty
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.res.State = &st
	for _, b := range st.Buttons {
		if !slices.Contains(r.res.Pressed, b) {
			r.res.Pressed = append(r.res.Pressed, b)
		}
	}
	if st.Hat >= 0 && !slices.Contains(r.res.Hats, st.Hat) {
		r.res.Hats = append(r.res.Hats, st.Hat)
	}
	for name, v := range st.Axes {
		a, ok := r.res.Axes[name]
		if !ok {
			a = axisRange{v, v}
		}
		r.res.Axes[name] = axisRange{min(a.Min, v), max(a.Max, v)}
	}
}

func (s *Server) readInput(ctx context.Context, in readArgs) (readResult, error) {
	dur := time.Duration(in.DurationMs) * time.Millisecond
	if dur == 0 {
		dur = defaultRead
	}
	if dur < 0 || dur > maxRead {
		return readResult{}, fmt.Errorf("durationMs deve estar entre 1 e %d", maxRead.Milliseconds())
	}
	list := s.rescan()
	d, err := findDevice(list, in.Device)
	if err != nil {
		return readResult{}, err
	}

	r := newReading()
	failed := make(chan error, 1)
	sink := tester.Sink{OnRaw: r.push, OnError: func(err error) { failed <- err }}
	var sess *tester.Session
	if d.API == devices.APIXInput {
		slot, note, err := pickSlot(list, d, in.Slot, tester.XInputSlots())
		if err != nil {
			return readResult{}, err
		}
		r.res.Note = note
		sess, err = tester.StartXInput(d.ID, slot, sink)
		if err != nil {
			return readResult{}, err
		}
	} else if sess, err = tester.StartHID(d.ID, sink); err != nil {
		return readResult{}, err
	}
	defer sess.Stop()

	select {
	case <-time.After(dur):
	case <-ctx.Done():
		return readResult{}, ctx.Err()
	case err := <-failed:
		return readResult{}, err
	}
	sess.Stop() // nothing writes to r from here on
	if r.res.State == nil {
		r.res.Note = "o controle não enviou nenhuma leitura: alguns só enviam quando algo é apertado"
	}
	return r.res, nil
}

// pickSlot chooses the XInput slot of a controller. Windows does not tell which
// one it is, so it assumes the same order, as tester.Pool does.
func pickSlot(list []devices.Device, d devices.Device, asked *int, connected []bool) (slot int, note string, err error) {
	if asked != nil {
		if *asked < 0 || *asked >= len(connected) {
			return 0, "", errors.New("slot XInput inválido")
		}
		if !connected[*asked] {
			return 0, "", errors.New("não há controle nesse slot XInput")
		}
		return *asked, "", nil
	}
	pos, total := 0, 0
	for _, t := range core.Targets(list) {
		if t.ID == d.ID {
			pos = total
		}
		if t.XInput {
			total++
		}
	}
	for i, ok := range connected {
		if !ok {
			continue
		}
		if pos == 0 {
			if total > 1 {
				note = fmt.Sprintf("há %d controles XInput e o slot %d foi deduzido: se for outro controle, informe slot", total, i)
			}
			return i, note, nil
		}
		pos--
	}
	return 0, "", errors.New("nenhum slot XInput livre para este controle")
}

// ---- battery and vibration ----------------------------------------------------

// batteryWait is enough for a Sony controller to send a few reports.
const batteryWait = 300 * time.Millisecond

func (s *Server) getPower(ctx context.Context, _ noArgs) (powerResult, error) {
	list := s.rescan()
	s.mu.Lock()
	pool := s.pool
	s.mu.Unlock()
	out := powerResult{Controllers: []powerInfo{}}
	connected := tester.XInputSlots()
	for _, d := range list {
		slot, note := -1, ""
		var reading *tester.Reading
		if pool != nil {
			if r, ok := pool.Reading(d.ID); ok {
				reading, slot = &r, r.Slot
			}
		}
		if reading == nil && d.API == devices.APIXInput {
			var err error
			if slot, note, err = pickSlot(list, d, nil, connected); err != nil {
				slot, note = -1, err.Error()
			}
		}
		p := core.GetPower(d, slot, reading)
		if reading == nil && !p.Battery.Known && d.Sony() {
			if b := tester.SampleBattery(ctx, d.ID, batteryWait); b != nil {
				p = core.GetPower(d, slot, &tester.Reading{Battery: b})
				p.IdleSeconds = nil // too short to measure
			}
		}
		out.Controllers = append(out.Controllers, powerInfo{d.ProfileKey(), d.Name, p, note})
	}
	return out, nil
}

func (s *Server) vibrate(ctx context.Context, in vibrateArgs) (vibrateResult, error) {
	list := s.rescan()
	d, err := findDevice(list, in.Device)
	if err != nil {
		return vibrateResult{}, err
	}
	strong, weak, dur := 1.0, 1.0, time.Second
	set(&strong, in.Strong)
	set(&weak, in.Weak)
	if in.DurationMs != 0 {
		dur = time.Duration(in.DurationMs) * time.Millisecond
	}
	slot, note := -1, ""
	if d.API == devices.APIXInput {
		if slot, note, err = pickSlot(list, d, in.Slot, tester.XInputSlots()); err != nil {
			return vibrateResult{}, err
		}
	}
	if err := core.Vibrate(ctx, &s.vibrator, d, slot, strong, weak, dur); err != nil {
		return vibrateResult{}, err
	}
	return vibrateResult{true, note}, nil
}

// ---- recording ------------------------------------------------------------------

func (s *Server) startRecording(ctx context.Context, _ noArgs) (recordingResult, error) {
	list := s.rescan()
	pool, err := s.beginRecording(list)
	if err != nil {
		return recordingResult{}, err
	}
	// Give the readers a moment, to report the ones that can't be opened.
	out := recordingResult{Devices: []tester.Status{}}
	for range 20 {
		if st := pool.Status(); len(st) >= len(list) {
			out.Devices = append(out.Devices, st...)
			break
		}
		select {
		case <-ctx.Done():
			return out, nil
		case <-time.After(50 * time.Millisecond):
		}
	}
	return out, nil
}

func (s *Server) beginRecording(list []devices.Device) (*tester.Pool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rec != nil {
		return nil, errors.New("já há uma gravação em andamento: encerre com stop_recording")
	}
	dir, err := s.logDir()
	if err != nil {
		return nil, err
	}
	rec, err := inputlog.Start(dir, time.Now(), nil)
	if err != nil {
		return nil, err
	}
	for _, d := range list {
		rec.Add(core.LogDevice(core.View(s.store, d)), time.Now())
	}
	targets := func() []tester.Target {
		if s.watcher == nil {
			return core.Targets(list)
		}
		return core.Targets(s.watcher.Devices())
	}
	s.rec = rec
	s.pool = tester.NewPool(targets, nil, func(st tester.State) { core.Record(rec, st) }, nil)
	s.pool.SetActive(true)
	s.pool.Start()
	slog.Info("recording buttons", "dir", dir)
	return s.pool, nil
}

func (s *Server) stopRecording(context.Context, noArgs) (inputlog.Summary, error) {
	sum, ok := s.finishRecording()
	if !ok {
		return sum, errors.New("não há gravação iniciada por start_recording")
	}
	return sum, nil
}

// ---- settings and Steam -----------------------------------------------------------

func (s *Server) getSettings(context.Context, noArgs) (settingsResult, error) {
	st := s.store.Settings()
	if st.OverlayCorner == "" {
		st.OverlayCorner = core.DefaultCorner
	}
	return settingsResult{st.PopupOnChange, st.Overlay, st.OverlayCorner, !st.OverlayHideInputs}, nil
}

func (s *Server) updateSettings(ctx context.Context, in updateSettingsArgs) (settingsResult, error) {
	if in.OverlayCorner != nil && !slices.Contains(core.OverlayCorners, *in.OverlayCorner) {
		return settingsResult{}, fmt.Errorf("posição inválida: use %s", strings.Join(core.OverlayCorners, ", "))
	}
	err := s.store.UpdateSettings(func(st *profiles.Settings) {
		set(&st.PopupOnChange, in.PopupOnChange)
		set(&st.Overlay, in.Overlay)
		set(&st.OverlayCorner, in.OverlayCorner)
		if in.OverlayInputs != nil {
			st.OverlayHideInputs = !*in.OverlayInputs
		}
	})
	if err != nil {
		return settingsResult{}, err
	}
	return s.getSettings(ctx, noArgs{})
}

func (s *Server) steamApply(_ context.Context, in deviceArgs) (steamApplyResult, error) {
	d, err := s.device(in.Device)
	if err != nil {
		return steamApplyResult{}, err
	}
	res, err := s.steam.Apply(s.store, d)
	if err != nil {
		return steamApplyResult{}, err
	}
	note := "Gravado. Vale a partir da próxima vez que a Steam abrir."
	if res.SteamRunning {
		note = "A Steam está aberta e desfaz a gravação ao sair. O servidor grava de novo quando ela fechar, " +
			"mas só se ainda estiver rodando: mantenha esta sessão aberta, feche a Steam (menu Steam → Sair) e abra de novo. " +
			"Se a sessão terminar antes, repita steam_apply com a Steam fechada."
	}
	return steamApplyResult{res, note}, nil
}
