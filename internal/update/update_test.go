package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

func TestPublicKeyIsValid(t *testing.T) {
	if _, err := PublicKey(); err != nil {
		t.Fatal(err)
	}
}

func TestCheck(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(nil)
	_, other, _ := ed25519.GenerateKey(nil)
	exe := []byte("new version")
	sum := sha256.Sum256(exe)
	good := Sign(key, "0.2.0", sum[:])
	changed := good
	changed.SHA256 = strings.Repeat("0", 64)
	renamed := Sign(key, "0.1.0", sum[:])
	renamed.Version = "0.2.0"

	for _, c := range []struct {
		name, tag string
		sig       any // nil: no file
		update    bool
		err       string
	}{
		{"signed", "v0.2.0", good, true, ""},
		{"same version", "v0.1.1", nil, false, ""},
		{"older", "v0.1.0", nil, false, ""},
		{"unsigned", "v0.2.0", nil, false, "não está assinada"},
		{"wrong key", "v0.2.0", Sign(other, "0.2.0", sum[:]), false, "não é válida"},
		{"changed digest", "v0.2.0", changed, false, "não é válida"},
		{"old release published as new", "v0.3.0", good, false, "da versão 0.2.0"},
		{"changed version", "v0.2.0", renamed, false, "não é válida"},
		{"garbage", "v0.2.0", "x", false, "inválido"},
		{"huge", "v0.2.0", strings.Repeat("x", 9000), false, "grande demais"},
	} {
		t.Run(c.name, func(t *testing.T) {
			mux := http.NewServeMux()
			srv := httptest.NewServer(mux)
			defer srv.Close()
			mux.HandleFunc("/repos/"+Repository+"/releases/latest", func(w http.ResponseWriter, _ *http.Request) {
				assets := []map[string]any{{"name": "gpm-mcp.exe", "url": srv.URL + "/mcp"}, {"name": Asset, "size": len(exe), "url": srv.URL + "/exe"}}
				if c.sig != nil {
					assets = append(assets, map[string]any{"name": SigAsset, "url": srv.URL + "/sig"})
				}
				json.NewEncoder(w).Encode(map[string]any{"tag_name": c.tag, "body": "notes", "assets": assets})
			})
			mux.HandleFunc("/exe", func(w http.ResponseWriter, _ *http.Request) { w.Write(exe) })
			mux.HandleFunc("/sig", func(w http.ResponseWriter, _ *http.Request) { json.NewEncoder(w).Encode(c.sig) })

			var progress int64
			p := &Provider{key: pub, base: srv.URL, client: srv.Client(), OnProgress: func(n, _ int64) { progress = n }}
			rel, err := p.Check(context.Background(), updater.CheckRequest{CurrentVersion: "0.1.1"})
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) || rel != nil {
					t.Fatalf("got %v, %v", rel, err)
				}
				return
			}
			if err != nil || (rel != nil) != c.update {
				t.Fatalf("got %v, %v", rel, err)
			}
			if rel == nil {
				return
			}
			if rel.Verification == nil || !bytes.Equal(rel.Verification.Digest, sum[:]) || rel.Verification.DigestAlgo != "sha256" {
				t.Fatal("the contents would not be checked")
			}
			var got bytes.Buffer
			if err := p.Download(context.Background(), rel, &got, nil); err != nil || !bytes.Equal(got.Bytes(), exe) || progress != int64(len(exe)) {
				t.Fatal(fmt.Sprint(got.String(), err, progress))
			}
		})
	}
}
