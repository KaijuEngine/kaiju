package assets

import (
	"bytes"
	"errors"
	"image"
	"io"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/engine/assets/content_archive"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func TestVirtualTextureAssetReaders(t *testing.T) {
	root := t.TempDir()
	imageData := image.NewNRGBA(image.Rect(0, 0, 512, 129))
	for i := range imageData.Pix {
		imageData.Pix[i] = byte(i % 251)
	}
	data, err := vt.Encode(imageData, vt.Linear)
	if err != nil {
		t.Fatal(err)
	}
	key := vt.AssetKey("test")
	if err := os.Mkdir(filepath.Join(root, "#svt"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, key), data, 0644); err != nil {
		t.Fatal(err)
	}
	files, err := NewFileDatabase(root)
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	archivePath := filepath.Join(root, "project.dat")
	archiveKey := []byte("test-key")
	entries := []content_archive.SourceContent{
		{Key: ".content-paths", RawData: []byte(`{"#svt/test":"svt-product"}`)},
		{Key: "svt-product", RawData: data},
		{Key: "neighbor", RawData: []byte("another asset")},
	}
	if err := content_archive.CreateArchiveFromFiles(nil, archivePath, entries, archiveKey); err != nil {
		t.Fatal(err)
	}
	archive, err := NewArchiveDatabase(archivePath, archiveKey)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	t.Chdir(root)
	debug := DebugContentDatabase{paths: map[string]string{key: key}}
	for _, d := range []Database{files, archive, debug} {
		p, err := vt.OpenAsset(d, key)
		if err != nil {
			t.Fatalf("%T %v", d, err)
		}
		c, err := vt.NewCache(p, 2)
		if err != nil {
			t.Fatal(err)
		}
		c.Request(vt.Page{X: 3, Y: 1})
		if changed, err := c.Update(1); err != nil || !changed {
			t.Fatalf("%T %v", d, err)
		}
		r, n, err := d.(interface {
			OpenAssetReader(string) (io.ReaderAt, int64, error)
		}).OpenAssetReader(key)
		if err != nil || n != int64(len(data)) {
			t.Fatalf("%T %d %v", d, n, err)
		}
		dst := make([]byte, 40)
		if count, err := r.ReadAt(dst, n-17); !errors.Is(err, io.EOF) || count != 17 || !bytes.Equal(dst[:17], data[n-17:]) {
			t.Fatalf("%T escaped asset bounds", d)
		}
		if _, err := r.ReadAt(dst, -1); err == nil {
			t.Fatalf("%T negative offset accepted", d)
		}
		switch d.(type) {
		case *ArchiveDatabase, *FileDatabase:
			d.Close()
			if _, err := r.ReadAt(dst, 5); !errors.Is(err, os.ErrClosed) {
				t.Fatalf("%T read after Close: %v", d, err)
			}
		}
	}
}
