//go:build windows

// Package mcpserver exposes GPM as a Model Context Protocol server, over
// stdio or streamable HTTP.
package mcpserver

import (
	"log/slog"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"gpm/internal/core"
	"gpm/internal/devices"
	"gpm/internal/inputlog"
	"gpm/internal/profiles"
	"gpm/internal/tester"
)

const instructions = `GPM gerencia os controles (gamepads) ligados a este computador Windows.
Comece por list_devices: o campo "key" identifica o controle nas outras ferramentas.
Para mapear botões, use read_input enquanto a pessoa aperta cada botão e depois update_profile.
O mapa só chega aos jogos pela Steam (steam_preview e depois steam_apply).
Para investigar defeitos, use start_recording, peça para apertar todos os botões e chame stop_recording.`

// Server holds what the tools share. All client sessions use the same one.
type Server struct {
	mcp      *mcp.Server
	store    *profiles.Store
	watcher  *devices.Watcher
	steam    core.SteamSync
	vibrator tester.Vibrator

	// Replaced in tests.
	rescan func() []devices.Device
	logDir func() (string, error)

	mu   sync.Mutex
	rec  *inputlog.Recorder
	pool *tester.Pool
}

// New starts watching the controllers. Call Close when done.
func New(store *profiles.Store, version string) (*Server, error) {
	s := newServer(store, version)
	s.watcher = devices.NewWatcher(s.onDevicesChanged)
	if err := s.watcher.Start(); err != nil {
		return nil, err
	}
	s.rescan = func() []devices.Device {
		s.watcher.Rescan()
		return s.watcher.Devices()
	}
	return s, nil
}

func newServer(store *profiles.Store, version string) *Server {
	s := &Server{store: store, logDir: core.LogDir}
	s.mcp = mcp.NewServer(
		&mcp.Implementation{Name: "gpm", Title: "GPM — Gerenciador de Gamepads", Version: version},
		&mcp.ServerOptions{Instructions: instructions, Logger: slog.Default()})
	s.addTools()
	return s
}

// MCP returns the protocol server, to run on a transport.
func (s *Server) MCP() *mcp.Server { return s.mcp }

// Close ends the recording in progress, if any, and stops watching.
func (s *Server) Close() {
	s.vibrator.StopAll()
	s.steam.Stop()
	s.finishRecording()
	if s.watcher != nil {
		s.watcher.Stop()
	}
}

func (s *Server) onDevicesChanged(ch devices.Change) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rec == nil {
		return
	}
	for _, d := range ch.Added {
		s.rec.Add(core.LogDevice(core.View(s.store, d)), time.Now())
	}
	for _, d := range ch.Removed {
		s.rec.Remove(d.ID, time.Now())
	}
	s.pool.Refresh()
}

// finishRecording returns false if nothing was being recorded.
func (s *Server) finishRecording() (inputlog.Summary, bool) {
	s.mu.Lock()
	rec, pool := s.rec, s.pool
	s.rec, s.pool = nil, nil
	s.mu.Unlock()
	if rec == nil {
		return inputlog.Summary{}, false
	}
	pool.Close()
	return rec.Close(time.Now()), true
}
