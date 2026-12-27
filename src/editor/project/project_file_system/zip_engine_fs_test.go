/******************************************************************************/
/* zip_engine_fs_test.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package project_file_system

import (
	"archive/zip"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestPackagedRuntimePin(t *testing.T) {
	// Exercise the real generator, including its walk order and exclusions.
	src := t.TempDir()
	for name, data := range map[string]string{
		"go.mod":         "module kaijuengine.com\n\ngo 1.27.0\n",
		"engine/host.go": "package engine",
		"engine.go":      "package main",
		"editor/ui.html": "editor only",
		"build/title.go": "project only",
		"main.ed.go":     "package main\nimport \"embed\"\n//go:embed *.go go.mod engine editor build\nvar files embed.FS\n",
		"src.zip":        "obsolete archive",
		"debug.exe123":   "debug binary",
	} {
		file := filepath.Join(src, name)
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(t.TempDir(), "src.zip")
	cmd := exec.Command("go", "run", "../../../generators/embed_src", "-dir", src, "-out", out)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate archive: %v\n%s", err, output)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	archive, err := NewZipEngineFS(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := archive.ReadFile("src.zip"); err == nil {
		t.Fatal("nested the old source archive")
	}
	_, want, err := readSDK(os.DirFS(src), runtimeSDK)
	if err != nil || archive.runtimePin() != want {
		t.Fatalf("packaged pin %q, want %q (%v)", archive.runtimePin(), want, err)
	}
	sdkFixture(t)
	EngineFS.EngineFileSystemInterface = archive
	root, pin, err := ManagedSDK("")
	if err != nil || pin != want {
		t.Fatalf("first installation: %s %v", pin, err)
	}
	// Make the source unreadable. A warm lookup must use the installed
	// tree, but must still reject a locally modified installation.
	for _, f := range archive.r.File {
		f.Method = 0xffff
	}
	if again, version, err := ManagedSDK(""); err != nil || again != root || version != want {
		t.Fatalf("cached lookup: %q %q %v", again, version, err)
	}
	if err := os.WriteFile(filepath.Join(root, "engine/host.go"), []byte("modified"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ManagedSDK(""); err == nil {
		t.Fatal("packaged pin bypassed installed SDK verification")
	}
}

func TestZipEngineFSMatchesSDKHash(t *testing.T) {
	mem := fstest.MapFS{
		"go.mod":             &fstest.MapFile{Data: []byte("module kaijuengine.com\n\ngo 1.27\n")},
		"engine/host.go":     &fstest.MapFile{Data: []byte("package engine\n")},
		"editor/ui/app.html": &fstest.MapFile{Data: []byte("<div>ok</div>")},
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, file := range mem {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		if _, err := w.Write(file.Data); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}

	zfs, err := NewZipEngineFS(buf.Bytes())
	if err != nil {
		t.Fatalf("NewZipEngineFS: %v", err)
	}

	data, err := zfs.ReadFile("editor/ui/app.html")
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(data) != "<div>ok</div>" {
		t.Fatalf("ReadFile = %q, want %q", data, "<div>ok</div>")
	}

	entries, err := zfs.ReadDir(".")
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("ReadDir(.) len = %d, want 3", len(entries))
	}

	_, wantHash, err := readSDK(mem, runtimeSDK)
	if err != nil {
		t.Fatalf("readSDK(mem): %v", err)
	}
	files, gotHash, err := readSDK(zfs, runtimeSDK)
	if err != nil {
		t.Fatalf("readSDK(zfs): %v", err)
	}
	if gotHash != wantHash {
		t.Fatalf("SDK hash mismatch: got %s, want %s", gotHash, wantHash)
	}
	if len(files) != 2 {
		t.Fatalf("SDK exported %d files, want 2 (editor/ should be skipped)", len(files))
	}

	// The same archive must supply editor files to native plugins without
	// changing the runtime SDK used by games.
	sdkFixture(t)
	EngineFS.EngineFileSystemInterface = zfs
	root, err := EditorModuleRoot()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(root, "editor/ui/app.html")); err != nil || !bytes.Equal(got, data) {
		t.Fatalf("editor file = %q, err %v", got, err)
	}
	if again, err := EditorModuleRoot(); err != nil || again != root {
		t.Fatalf("expected to reuse %s, got %s, err %v", root, again, err)
	}
	if game, pin, err := ManagedSDK(""); err != nil || game == root || pin != wantHash {
		t.Fatalf("unexpected game SDK %s, pin %s, err %v", game, pin, err)
	}
}
