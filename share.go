package main

import (
	"encoding/base64"
	"os"
	"strings"

	"gpm/internal/core"
	"gpm/internal/profiles"
	"gpm/internal/share"
)

// SharedView is what the share dialog shows.
type SharedView struct {
	Code string `json:"code"`
	Link string `json:"link"`
	QR   string `json:"qr"` // data URL; empty if the profile does not fit
}

// ShareProfile makes the code, the link and the QR code of a profile.
func (s *GPMService) ShareProfile(p profiles.Profile) (SharedView, error) {
	code, err := share.From(p).Code()
	if err != nil {
		return SharedView{}, err
	}
	v := SharedView{Code: code, Link: share.Link(code)}
	if png, err := share.QR(v.Link); err == nil {
		v.QR = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	}
	return v, nil
}

// ExportProfile saves a profile to a file the user picks. It returns the path,
// or an empty one if the user gave up.
func (s *GPMService) ExportProfile(p profiles.Profile) (string, error) {
	sp := share.From(p)
	b, err := sp.File()
	if err != nil {
		return "", err
	}
	path, err := s.app.Dialog.SaveFile().
		SetFilename(sp.FileName()).
		AddFilter("Perfil do GPM (*.gpm.json)", "*"+share.FileSuffix).
		AttachToWindow(s.window).
		PromptForSingleSelection()
	// Wails does not export the error it returns when the user cancels.
	if path == "" && (err == nil || strings.Contains(err.Error(), "cancelled by user")) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return path, os.WriteFile(path, b, 0o644)
}

// ReadShared checks a file's contents, a code or a link, without saving it.
func (s *GPMService) ReadShared(text string) (share.Profile, error) { return core.ReadShared(text) }

// ImportProfile applies a shared profile to a controller, or to its model if
// key is empty.
func (s *GPMService) ImportProfile(key, text string) (profiles.Profile, error) {
	p, err := core.ImportProfile(s.store, s.watcher.Devices(), key, text)
	if err == nil {
		s.app.Event.Emit("profiles:changed", nil)
	}
	return p, err
}
