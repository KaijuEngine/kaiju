// Package the final release bytes in a signed manifest. Only the trusted
// release job receives the signing seed. No signing material goes into src.zip.
package main

import (
	"crypto/ed25519"
	"debug/buildinfo"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"kaijuengine.com/editor/internal/updater"
)

func main() {
	if err := publish(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func publish() error {
	seed, err := base64.StdEncoding.DecodeString(os.Getenv("NIGHTLY_SEED"))
	if err != nil || len(seed) != ed25519.SeedSize {
		return fmt.Errorf("invalid nightly signing seed")
	}
	if len(os.Args) != 4 {
		return fmt.Errorf("expected artifact directory, tag and source revision")
	}
	root := os.Args[1]
	m := updater.Manifest{Protocol: updater.Protocol, Tag: os.Args[2], Revision: os.Args[3]}
	for _, target := range []struct{ job, name, system string }{
		{"windows", "kaiju.exe", "windows"}, {"linux", "kaiju-linux", "linux"}, {"macos", "kaiju-macos", "darwin"},
	} {
		path := filepath.Join(root, "kaiju-editor-"+target.job, target.name)
		st, err := os.Stat(path)
		if os.IsNotExist(err) && target.system == "darwin" {
			continue
		}
		if err != nil {
			return err
		}
		info, err := buildinfo.ReadFile(path)
		if err != nil {
			return err
		}
		a := updater.Asset{Name: target.name, Size: st.Size()}
		for _, v := range info.Settings {
			switch v.Key {
			case "GOOS":
				a.OS = v.Value
			case "GOARCH":
				a.Arch = v.Value
			}
		}
		if a.OS != target.system {
			return fmt.Errorf("unexpected target %s", path)
		}
		if a.SHA256, err = updater.Digest(path); err != nil {
			return err
		}
		m.Assets = append(m.Assets, a)
	}
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	sig := ed25519.Sign(ed25519.NewKeyFromSeed(seed), data)
	if _, err = updater.Verify(data, sig, m.Tag, os.Getenv("NIGHTLY_KEYS")); err != nil {
		return err
	}
	dir := filepath.Join(root, "metadata")
	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, "nightly.json"), data, 0644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "nightly.sig"), sig, 0644)
}
