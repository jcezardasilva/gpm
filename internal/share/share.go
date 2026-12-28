// Package share turns a controller profile into something that can be sent to
// another person or computer without any server: a file, a short code, a link
// that carries the code, and a QR code of that link.
package share

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"rsc.io/qr"

	"gpm/internal/profiles"
)

const (
	// PageURL opens a shared profile on any device. The profile goes after the
	// "#", which browsers never send to the server. Source: docs/p/index.html.
	PageURL = "https://jcezardasilva.github.io/gpm/p/"

	// FileSuffix ends the name of the exported files.
	FileSuffix = ".gpm.json"

	version    = 1
	codePrefix = "GPM1."
	maxText    = 64 << 10 // far above any real profile
	maxButtons = 256
	maxAlias   = 48 // same as the text field
	maxName    = 128
)

// Profile is the shareable part of a profile. It leaves out whatever
// identifies the physical controller: the serial number, which may be a
// Bluetooth address, and the profile key, which contains it.
type Profile struct {
	VID       string            `json:"vid"`
	PID       string            `json:"pid"`
	Name      string            `json:"name"`
	Alias     string            `json:"alias,omitempty"`
	Platform  string            `json:"platform"`
	Layout    string            `json:"layout,omitempty"`
	Color     string            `json:"color,omitempty"`
	ButtonMap map[string]string `json:"buttonMap"`
	Deadzone  float64           `json:"deadzone"`
	InvertY   bool              `json:"invertY"`
}

type envelope struct {
	GPM     int      `json:"gpm"` // format version
	Profile *Profile `json:"profile"`
}

// From copies the shareable part of p.
func From(p profiles.Profile) Profile {
	m := maps.Clone(p.ButtonMap)
	if m == nil {
		m = map[string]string{}
	}
	return Profile{VID: p.VID, PID: p.PID, Name: p.Name, Alias: p.Alias, Platform: p.Platform,
		Layout: p.Layout, Color: p.Color, ButtonMap: m, Deadzone: p.Deadzone, InvertY: p.InvertY}
}

// ModelKey is the profile key shared by all controllers of this model.
func (s Profile) ModelKey() string { return s.VID + ":" + s.PID }

// ApplyTo copies the configuration into p, which keeps its own identity. An
// alias the user already gave to the controller also stays.
func (s Profile) ApplyTo(p *profiles.Profile) {
	if p.VID == "" {
		p.VID, p.PID, p.Name = s.VID, s.PID, s.Name
	}
	if p.Alias == "" {
		p.Alias = s.Alias
	}
	p.Platform, p.Layout, p.Color = s.Platform, s.Layout, s.Color
	p.ButtonMap, p.Deadzone, p.InvertY = maps.Clone(s.ButtonMap), s.Deadzone, s.InvertY
}

// File returns the contents of an exported file.
func (s Profile) File() ([]byte, error) {
	b, err := json.MarshalIndent(envelope{version, &s}, "", "  ")
	return append(b, '\n'), err
}

// FileName suggests a name for the exported file.
func (s Profile) FileName() string {
	name := s.Alias
	if name == "" {
		name = s.Name
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '-'
		}
		return r
	}, name)
	if name = strings.Trim(name, " ."); name == "" {
		name = "controle"
	}
	return name + FileSuffix
}

// Code returns the profile as text: "GPM1." and compressed JSON in base64url.
func (s Profile) Code() (string, error) {
	b, err := json.Marshal(envelope{version, &s})
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	w, _ := zlib.NewWriterLevel(&buf, zlib.BestCompression)
	w.Write(b)
	if err := w.Close(); err != nil {
		return "", err
	}
	return codePrefix + base64.RawURLEncoding.EncodeToString(buf.Bytes()), nil
}

// Link returns the address that opens a code on any device.
func Link(code string) string { return PageURL + "#" + code }

// QR returns a PNG with text, usually a link. It must be shown at its own size:
// shrinking it distorts the modules and cameras stop reading it. A screen has
// no dirt or scratches, so the lowest correction level gives larger modules.
func QR(text string) ([]byte, error) {
	c, err := qr.Encode(text, qr.L)
	if err != nil {
		return nil, fmt.Errorf("o perfil não cabe num QR code: %w", err)
	}
	c.Scale = 5
	return c.PNG(), nil
}

var (
	errFormat = errors.New("isto não é um perfil do GPM")
	errBroken = errors.New("o código do perfil está incompleto ou foi alterado: copie-o de novo")
	idRe      = regexp.MustCompile(`^[0-9A-F]{4}$`)
)

// Parse reads the contents of a file, a code or a link. The text comes from
// other people: the button map and the other settings still have to be
// validated before being saved.
func Parse(text string) (Profile, error) {
	text = strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	if len(text) > maxText {
		return Profile{}, errFormat
	}
	raw := []byte(text)
	if !strings.HasPrefix(text, "{") {
		i := strings.Index(text, codePrefix)
		if i < 0 {
			return Profile{}, errFormat
		}
		words := strings.Fields(text[i+len(codePrefix):])
		if len(words) == 0 {
			return Profile{}, errBroken
		}
		var err error
		if raw, err = inflate(words[0]); err != nil { // there may be a message after it
			// Chat apps and e-mails may break a long code into lines.
			if raw, err = inflate(strings.Join(words, "")); err != nil {
				return Profile{}, errBroken
			}
		}
	}
	var e envelope
	if err := json.Unmarshal(raw, &e); err != nil || e.GPM < 1 || e.Profile == nil {
		return Profile{}, errFormat
	}
	if e.GPM > version {
		return Profile{}, errors.New("este perfil foi criado por uma versão mais nova do GPM: atualize o app")
	}
	p := *e.Profile
	p.VID, p.PID = strings.ToUpper(p.VID), strings.ToUpper(p.PID)
	if !idRe.MatchString(p.VID) || !idRe.MatchString(p.PID) || len(p.ButtonMap) > maxButtons {
		return Profile{}, errFormat
	}
	p.Alias, p.Name = clean(p.Alias, maxAlias), clean(p.Name, maxName)
	if p.Name == "" {
		p.Name = p.ModelKey()
	}
	if p.ButtonMap == nil {
		p.ButtonMap = map[string]string{}
	}
	return p, nil
}

func inflate(code string) ([]byte, error) {
	z, err := base64.RawURLEncoding.DecodeString(code)
	if err != nil {
		return nil, err
	}
	r, err := zlib.NewReader(bytes.NewReader(z))
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(r, maxText+1)) // the checksum is verified at the end
	if err == nil && len(raw) > maxText {
		err = errBroken
	}
	return raw, err
}

func clean(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)
	if utf8.RuneCountInString(s) > limit {
		s = string([]rune(s)[:limit])
	}
	return strings.TrimSpace(s)
}
