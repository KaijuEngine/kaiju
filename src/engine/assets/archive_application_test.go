// Copyright (c) 2015-present Brent Farris. MIT License.
package assets

import (
	"errors"
	"kaijuengine.com/engine/assets/content_archive"
	"os"
	"path/filepath"
	"testing"
)

type applicationArchiveTestHandle struct {
	file         *os.File
	offset, size int64
	fallback     []byte
	openErr      error
	reads        int
}

func (h *applicationArchiveTestHandle) OpenApplicationAssetFile(string) (*os.File, int64, int64, error) {
	return h.file, h.offset, h.size, h.openErr
}
func (h *applicationArchiveTestHandle) ReadApplicationAsset(string) ([]byte, error) {
	h.reads++
	return h.fallback, nil
}

func TestApplicationArchiveFile(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "game.dat")
	key := []byte("example")
	if err := content_archive.CreateArchiveFromFiles(nil, name, []content_archive.SourceContent{{Key: "a", RawData: []byte("triangle")}}, key); err != nil {
		t.Fatal(err)
	}
	payload, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	apk := filepath.Join(dir, "archive.bin")
	if err = os.WriteFile(apk, append(append([]byte("abc"), payload...), 1, 2, 3), 0600); err != nil {
		t.Fatal(err)
	}
	n := int64(len(payload))
	for _, sample := range []struct {
		offset, size int64
		valid        bool
	}{{3, n, true}, {3, n - 1, false}, {-1, n, false}, {3, 1 << 62, false}, {0, n, false}} {
		f, err := os.Open(apk)
		if err != nil {
			t.Fatal(err)
		}
		h := &applicationArchiveTestHandle{file: f, offset: sample.offset, size: sample.size}
		a, err := openApplicationArchive(h, "game.dat", key)
		if (err == nil) != sample.valid || h.reads != 0 {
			t.Fatalf("%+v: %v (%d reads)", sample, err, h.reads)
		}
		if err == nil {
			b, err := a.Read("a")
			if err != nil || string(b) != "triangle" {
				t.Fatal(string(b), err)
			}
			if err = a.Close(); err != nil {
				t.Fatal(err)
			}
		}
		if err = f.Close(); !errors.Is(err, os.ErrClosed) {
			t.Fatal("file not closed", err)
		}
	}
	h := &applicationArchiveTestHandle{openErr: errors.ErrUnsupported, fallback: payload}
	a, err := openApplicationArchive(h, "game.dat", key)
	if err != nil || h.reads != 1 {
		t.Fatal("compressed fallback", err)
	}
	a.Close()
	h.openErr = os.ErrPermission
	if _, err = openApplicationArchive(h, "game.dat", key); !errors.Is(err, os.ErrPermission) || h.reads != 1 {
		t.Fatal("unexpected fallback", err)
	}
}
