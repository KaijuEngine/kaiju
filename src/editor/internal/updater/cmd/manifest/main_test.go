package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/internal/updater"
)

// Sign real Go executables with an ephemeral key. A release may omit macOS.
func TestSignRelease(t *testing.T) {
	root := t.TempDir()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	keys := base64.StdEncoding.EncodeToString(pub)
	t.Setenv("NIGHTLY_KEYS", keys)
	t.Setenv("NIGHTLY_SEED", base64.StdEncoding.EncodeToString(key.Seed()))
	orig := os.Args
	defer func() { os.Args = orig }()
	const tag = "26.12.26.3-nightly"
	os.Args = []string{"manifest", root, tag, "test-commit"}
	src := filepath.Join(root, "fixture.go")
	if err = os.WriteFile(src, []byte("package main\nfunc main(){}"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, target := range []struct{ system, arch, job, name string }{
		{"windows", "amd64", "windows", "kaiju.exe"}, {"linux", "amd64", "linux", "kaiju-linux"}, {"darwin", "arm64", "macos", "kaiju-macos"},
	} {
		path := filepath.Join(root, "kaiju-editor-"+target.job, target.name)
		cmd := exec.CommandContext(t.Context(), "go", "build", "-o", path, src)
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+target.system, "GOARCH="+target.arch)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("fixture: %v %s", err, b)
		}
		if target.system == "windows" {
			continue
		}
		if err = publish(); err != nil {
			t.Fatal(err)
		}
		metadata := filepath.Join(root, "metadata")
		data, err := os.ReadFile(filepath.Join(metadata, "nightly.json"))
		if err != nil {
			t.Fatal(err)
		}
		sig, err := os.ReadFile(filepath.Join(metadata, "nightly.sig"))
		if err != nil {
			t.Fatal(err)
		}
		m, err := updater.Verify(data, sig, tag, keys)
		if err != nil {
			t.Fatal(err)
		}
		if m.Revision != "test-commit" || m.Assets[len(m.Assets)-1].Arch != target.arch || m.Assets[len(m.Assets)-1].Name != target.name {
			t.Fatal(m)
		}
		if err = os.Rename(metadata, metadata+"-"+target.job); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("NIGHTLY_KEYS", "")
	if err = publish(); err == nil {
		t.Fatal("published with incorrect key")
	}
}
