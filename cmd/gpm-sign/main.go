// Command gpm-sign signs the releases of GPM. See docs/design.md, 3.10.
//
//	gpm-sign keygen <private key file>   creates a key and prints the public one
//	gpm-sign sign <version> <gpm.exe>    writes <gpm.exe>.sig
//
// sign takes the private key from the environment variable GPM_SIGNING_KEY.
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"gpm/internal/update"
)

func main() {
	var err error
	switch args := os.Args[1:]; {
	case len(args) == 2 && args[0] == "keygen":
		err = keygen(args[1])
	case len(args) == 3 && args[0] == "sign":
		err = sign(strings.TrimPrefix(args[1], "v"), args[2])
	default:
		err = errors.New("use: gpm-sign keygen <arquivo> | gpm-sign sign <versão> <gpm.exe>")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "gpm-sign:", err)
		os.Exit(1)
	}
}

func keygen(path string) error {
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		return err
	}
	// O_EXCL: losing an existing key would leave every installed copy without updates.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(base64.StdEncoding.EncodeToString(key.Seed()))
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	fmt.Println(base64.StdEncoding.EncodeToString(pub))
	return nil
}

func sign(version, path string) error {
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(os.Getenv("GPM_SIGNING_KEY")))
	if err != nil || len(seed) != ed25519.SeedSize {
		return errors.New("GPM_SIGNING_KEY está vazia ou não é uma chave válida")
	}
	key := ed25519.NewKeyFromSeed(seed)
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(b)
	s := update.Sign(key, version, sum[:])
	// A release signed with another key would be refused by every installed copy.
	trusted, err := update.PublicKey()
	if err != nil {
		return err
	}
	if _, err := s.Verify(trusted, version); err != nil {
		return errors.New("a chave privada não corresponde à chave pública do app")
	}
	out, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(path+".sig", out, 0o644)
}
