// Package update finds new versions of GPM on GitHub and checks that they were
// signed by the author.
//
// Each release has gpm.exe and gpm.exe.sig. The signature covers the version
// together with the contents, so an old release, although signed, cannot be
// published again as a new one.
package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

const (
	Repository = "jcezardasilva/gpm"
	Asset      = "gpm.exe"
	SigAsset   = Asset + ".sig"
)

// Variables only so that a test build can replace them with -ldflags -X.
var (
	// publicKey verifies the releases. Its private key is not in the
	// repository: whoever has it can publish updates.
	publicKey = "qoh0kRPRPbNgWAAZW9q9Kw7jq5iVqznSBasbZkqRuzA="
	apiBase   = "" // the one of GitHub
)

// Signature is the content of the .sig file.
type Signature struct {
	Version   string `json:"version"` // without the "v"
	SHA256    string `json:"sha256"`
	Signature []byte `json:"signature"`
}

func message(version, digest string) []byte {
	return fmt.Appendf(nil, "gpm-update-v1\n%s\n%s\n%s\n", Asset, version, digest)
}

// Sign makes the signature of a version whose contents have this SHA-256.
func Sign(key ed25519.PrivateKey, version string, digest []byte) Signature {
	h := hex.EncodeToString(digest)
	return Signature{version, h, ed25519.Sign(key, message(version, h))}
}

// Verify returns the SHA-256 that the file of this version must have.
func (s Signature) Verify(key ed25519.PublicKey, version string) ([]byte, error) {
	if !ed25519.Verify(key, message(s.Version, s.SHA256), s.Signature) {
		return nil, errors.New("a assinatura não é válida")
	}
	if s.Version != version {
		return nil, fmt.Errorf("a assinatura é da versão %s, não da %s", s.Version, version)
	}
	digest, err := hex.DecodeString(s.SHA256)
	if err != nil || len(digest) != 32 {
		return nil, errors.New("a assinatura tem um resumo inválido")
	}
	return digest, nil
}

// PublicKey is the one that this build trusts.
func PublicKey() (ed25519.PublicKey, error) {
	k, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil || len(k) != ed25519.PublicKeySize {
		return nil, errors.New("a chave pública desta compilação é inválida")
	}
	return k, nil
}

// Provider is the source of updates for the Wails updater.
type Provider struct {
	OnProgress func(written, total int64)

	key    ed25519.PublicKey
	base   string
	client *http.Client
}

// NewProvider uses the GitHub releases.
func NewProvider() (*Provider, error) {
	key, err := PublicKey()
	if err != nil {
		return nil, err
	}
	// The time limit includes the download, which may be slow.
	return &Provider{key: key, base: apiBase, client: &http.Client{Timeout: 15 * time.Minute}}, nil
}

func (p *Provider) Name() string { return "github" }

func (p *Provider) github(match github.AssetMatcher) (*github.Provider, error) {
	return github.New(github.Config{Repository: Repository, BaseURL: p.base, HTTPClient: p.client, AssetMatcher: match})
}

// Check returns the latest release if it is newer. One without a valid
// signature is an error.
func (p *Provider) Check(ctx context.Context, req updater.CheckRequest) (*updater.Release, error) {
	var sig *updater.Release // downloads the signature
	gh, err := p.github(func(_ updater.CheckRequest, assets []github.ReleaseAsset) int {
		exe := -1
		for i, a := range assets {
			switch a.Name {
			case Asset:
				exe = i
			case SigAsset:
				sig = &updater.Release{Metadata: map[string]any{"github.asset.url": a.URL}}
			}
		}
		return exe
	})
	if err != nil {
		return nil, err
	}
	rel, err := gh.Check(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("sem resposta válida do GitHub. Verifique sua conexão e tente mais tarde (%w)", err)
	}
	if rel == nil {
		return nil, nil
	}
	if sig == nil {
		return nil, fmt.Errorf("a versão %s não está assinada", rel.Version)
	}
	buf := limited{max: 4096}
	if err := gh.Download(ctx, sig, &buf, nil); err != nil {
		return nil, fmt.Errorf("baixando a assinatura: %w", err)
	}
	var s Signature
	if err := json.Unmarshal(buf.Bytes(), &s); err != nil {
		return nil, errors.New("o arquivo de assinatura é inválido")
	}
	digest, err := s.Verify(p.key, rel.Version)
	if err != nil {
		return nil, err
	}
	// The updater refuses a file with any other contents.
	rel.Verification = &updater.Verification{DigestAlgo: "sha256", Digest: digest}
	return rel, nil
}

func (p *Provider) Download(ctx context.Context, rel *updater.Release, dst io.Writer, onProgress func(written, total int64)) error {
	gh, err := p.github(nil)
	if err != nil {
		return err
	}
	return gh.Download(ctx, rel, dst, func(written, total int64) {
		if onProgress != nil {
			onProgress(written, total)
		}
		if p.OnProgress != nil {
			p.OnProgress(written, total)
		}
	})
}

type limited struct {
	bytes.Buffer
	max int
}

func (l *limited) Write(b []byte) (int, error) {
	if l.Len()+len(b) > l.max {
		return 0, errors.New("arquivo grande demais")
	}
	return l.Buffer.Write(b)
}
