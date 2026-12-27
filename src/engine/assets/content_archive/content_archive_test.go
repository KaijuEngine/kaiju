package content_archive

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestReadArchivePayloadsOnDemand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "game.dat")
	key := []byte("key")
	payload := bytes.Repeat([]byte{1, 2, 3, 4, 5}, 10000)
	files := []SourceContent{{Key: "mesh", RawData: payload}, {Key: "other", RawData: []byte("hello")}}
	if err := CreateArchiveFromFiles(nil, path, files, key); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	desktop, err := OpenArchiveFile(path, key)
	if err != nil {
		t.Fatal(err)
	}
	defer desktop.Close()
	memory, err := OpenArchiveFromBytes(raw, key)
	if err != nil {
		t.Fatal(err)
	}
	for _, arc := range []*Archive{desktop, memory} {
		if n, ok := arc.AssetSize("mesh"); !ok || n != len(payload) {
			t.Fatalf("wrong indexed size: %d, %t", n, ok)
		}
		if _, ok := arc.AssetSize("missing"); ok {
			t.Fatal("unknown asset has a size")
		}
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				for _, file := range files {
					data, err := arc.Read(file.Key)
					if err != nil || !bytes.Equal(data, file.RawData) {
						t.Errorf("%s: payload mismatch: %v", file.Key, err)
						return
					}
					data[0] ^= 1 // each read is independent
				}
			})
		}
		wg.Wait()
	}
	// A payload change after opening must be detected on read. On desktop
	// this also verifies that opening the archive didn't copy its contents.
	offset := memory.assets["mesh"].Offset
	raw[offset] ^= 1
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteAt(raw[offset:offset+1], int64(offset))
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	for _, arc := range []*Archive{desktop, memory} {
		if _, err := arc.Read("mesh"); err == nil {
			t.Fatal("corrupt payload accepted")
		}
		if _, err := arc.Read("other"); err != nil {
			t.Fatal(err)
		}
		if err := arc.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := arc.Read("other"); !errors.Is(err, os.ErrClosed) {
			t.Fatalf("after close: %v", err)
		}
	}
}

func TestArchiveRejectsInvalidIndexRanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "game.dat")
	if err := CreateArchiveFromFiles(nil, path, []SourceContent{{Key: "m", RawData: []byte("asset")}}, nil); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, end := range []int{0, 17, 18, 25, 36, 40} {
		if _, err := OpenArchiveFromBytes(raw[:end], nil); err == nil {
			t.Fatalf("accepted %d-byte truncated archive", end)
		}
	}
	for _, offset := range []uint64{0, 18, 35, ^uint64(0)} {
		binary.LittleEndian.PutUint64(raw[20:], offset)
		if _, err := OpenArchiveFromBytes(raw, nil); err == nil {
			t.Fatalf("accepted offset %d", offset)
		}
	}
}
