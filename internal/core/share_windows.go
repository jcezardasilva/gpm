//go:build windows

package core

import (
	"errors"
	"fmt"

	"gpm/internal/devices"
	"gpm/internal/profiles"
	"gpm/internal/share"
)

// ReadShared parses and validates a shared profile: a file's contents, a code
// or a link.
func ReadShared(text string) (share.Profile, error) {
	sp, err := share.Parse(text)
	if err != nil {
		return sp, err
	}
	var p profiles.Profile
	sp.ApplyTo(&p)
	if err := ValidateProfile(p); err != nil {
		return sp, fmt.Errorf("perfil inválido: %w", err)
	}
	return sp, nil
}

// ImportProfile applies a shared profile to the controller with that key,
// connected or already saved. An empty key saves it for the model: controllers
// of that model that have no profile yet start from it.
func ImportProfile(store *profiles.Store, connected []devices.Device, key, text string) (profiles.Profile, error) {
	sp, err := ReadShared(text)
	if err != nil {
		return profiles.Profile{}, err
	}
	if key == "" {
		key = sp.ModelKey()
	}
	model := key
	var dev *devices.Device
	for _, d := range connected {
		if d.ProfileKey() == key {
			dev, model = &d, d.ModelKey()
			break
		}
	}
	return store.Update(key, model, func(p *profiles.Profile) error {
		if dev != nil {
			FillDevice(p, *dev)
		} else if p.VID == "" && key != sp.ModelKey() {
			return errors.New("nenhum controle conectado nem perfil salvo com essa chave")
		}
		sp.ApplyTo(p)
		return ValidateProfile(*p)
	})
}
