//go:build unix

package filesystem

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestTemplateDirectoryModes(t *testing.T) {
	var data bytes.Buffer
	w := zip.NewWriter(&data)
	// Templates written with Writer.Create have no directory attributes.
	if _, err := w.Create("Content/"); err != nil {
		t.Fatal(err)
	}
	private := &zip.FileHeader{Name: "Local/"}
	private.SetMode(os.ModeDir | 0700)
	if _, err := w.CreateHeader(private); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	r, err := zip.NewReader(bytes.NewReader(data.Bytes()), int64(data.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	if err := UnzipReaderExcept(r, dest); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Content", "Local"} {
		info, err := os.Stat(filepath.Join(dest, name))
		if err != nil {
			t.Fatal(err)
		}
		mode := info.Mode().Perm()
		if mode&0100 == 0 {
			t.Errorf("cannot enter %s after extraction (mode %o)", name, mode)
		}
		if name == "Local" && mode&0077 != 0 {
			t.Errorf("expanded private directory permissions to %o", mode)
		}
	}
}

func TestZipDirectoryMode(t *testing.T) {
	src := t.TempDir()
	if err := os.Mkdir(filepath.Join(src, "Content"), 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "project.zip")
	if err := Zip(src, path, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	r, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if len(r.File) != 1 || r.File[0].Name != "Content/" {
		t.Fatal("missing empty directory")
	}
	if mode := r.File[0].Mode(); !mode.IsDir() || mode.Perm()&0100 == 0 {
		t.Errorf("archive directory mode %v does not allow traversal", mode)
	}
}
