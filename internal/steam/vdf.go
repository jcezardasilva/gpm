package steam

import (
	"errors"
	"strings"
)

const bindKey = `"SDL_GamepadBind"`

// SetBinding returns config.vdf content with line stored in SDL_GamepadBind,
// replacing any existing mapping for the same GUID. Everything else in the
// file is kept byte for byte.
func SetBinding(vdf, line string) (string, error) {
	guid, _, ok := strings.Cut(line, ",")
	if !ok || guid == "" {
		return "", errors.New("linha de mapeamento inválida")
	}
	if !strings.HasPrefix(strings.TrimLeft(vdf, "\ufeff \t\r\n"), `"InstallConfigStore"`) {
		return "", errors.New("config.vdf com formato inesperado")
	}

	switch strings.Count(vdf, bindKey) {
	case 0:
		// Add the key at the end of the root InstallConfigStore block.
		end := strings.LastIndex(vdf, "}")
		if end < 0 {
			return "", errors.New("config.vdf sem bloco raiz")
		}
		entry := "\t" + bindKey + "\t\t\"" + line + "\"\n"
		return vdf[:end] + entry + vdf[end:], nil
	case 1:
	default:
		return "", errors.New("config.vdf tem mais de uma chave SDL_GamepadBind")
	}

	k := strings.Index(vdf, bindKey) + len(bindKey)
	start := k + strings.IndexByte(vdf[k:], '"') // opening quote of the value
	if start < k {
		return "", errors.New("SDL_GamepadBind sem valor")
	}
	end, err := closingQuote(vdf, start+1)
	if err != nil {
		return "", err
	}

	var entries []string
	for _, e := range strings.Split(vdf[start+1:end], "\n") {
		e = strings.TrimRight(e, "\r")
		if e == "" {
			continue
		}
		if g, _, _ := strings.Cut(e, ","); strings.EqualFold(g, guid) {
			continue
		}
		entries = append(entries, e)
	}
	entries = append(entries, line)
	return vdf[:start+1] + strings.Join(entries, "\n") + vdf[end:], nil
}

// GetBinding returns the mapping stored for guid, if any.
func GetBinding(vdf, guid string) (string, bool) {
	k := strings.Index(vdf, bindKey)
	if k < 0 {
		return "", false
	}
	k += len(bindKey)
	start := k + strings.IndexByte(vdf[k:], '"')
	if start < k {
		return "", false
	}
	end, err := closingQuote(vdf, start+1)
	if err != nil {
		return "", false
	}
	for _, e := range strings.Split(vdf[start+1:end], "\n") {
		e = strings.TrimRight(e, "\r")
		if g, _, _ := strings.Cut(e, ","); strings.EqualFold(g, guid) {
			return e, true
		}
	}
	return "", false
}

// closingQuote finds the quote ending a VDF string that starts at i,
// honouring backslash escapes.
func closingQuote(s string, i int) (int, error) {
	for ; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return i, nil
		}
	}
	return 0, errors.New("valor de SDL_GamepadBind sem aspas de fechamento")
}
