package content_archive

import (
	"fmt"
	"io"
	"path/filepath"
	"syscall/js"
)

// Keep the downloaded bytes in the browser, outside the Go heap. The normal
// archive reader copies just the index and requested assets into WASM.
type webSource struct{ data js.Value }
type webParts struct{ common, pack webSource }

func (s webParts) ReadAt(p []byte, offset int64) (int, error) {
	n := int64(s.common.data.Length())
	if offset >= n {
		return s.pack.ReadAt(p, offset-n)
	}
	return s.common.ReadAt(p, offset)
}

func openPlatformArchive(path string, key []byte) (*Archive, error) {
	archives := js.Global().Get("kaijuArchives")
	if archives.Type() != js.TypeObject {
		return nil, fmt.Errorf("web archive %q not preloaded", path)
	}
	data := archives.Get(filepath.Base(path))
	if data.Type() != js.TypeObject || !data.InstanceOf(js.Global().Get("Uint8Array")) {
		return nil, fmt.Errorf("missing web archive %q", path)
	}
	common := webSource{data}
	arc, err := openArchive(common, int64(data.Length()), key)
	pack := archives.Get("textures")
	if err != nil || filepath.Base(path) != "game.dat" || !pack.Truthy() {
		return arc, err
	}
	if !pack.InstanceOf(js.Global().Get("Uint8Array")) {
		return nil, fmt.Errorf("invalid web texture package")
	}
	extra := webSource{pack}
	textures, err := openArchive(extra, int64(pack.Length()), key)
	if err != nil {
		return nil, err
	}
	for name, asset := range textures.assets {
		if old, ok := arc.assets[name]; !ok || old.Size != 1 {
			return nil, fmt.Errorf("texture package does not match archive: %s", name)
		}
		asset.Offset += uint64(data.Length())
		arc.assets[name] = asset
	}
	arc.source = webParts{common, extra}
	return arc, nil
}

func (s webSource) ReadAt(p []byte, offset int64) (int, error) {
	if offset < 0 {
		return 0, fmt.Errorf("negative archive offset %d", offset)
	}
	if len(p) == 0 {
		return 0, nil
	}
	size := int64(s.data.Length())
	if offset >= size {
		return 0, io.EOF
	}
	n := js.CopyBytesToGo(p, s.data.Call("subarray", offset, min(size, offset+int64(len(p)))))
	if n != len(p) {
		return n, io.EOF
	}
	return n, nil
}
