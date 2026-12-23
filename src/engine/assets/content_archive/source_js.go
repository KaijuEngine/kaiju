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

func openPlatformArchive(path string, key []byte) (*Archive, error) {
	archives := js.Global().Get("kaijuArchives")
	if archives.Type() != js.TypeObject {
		return nil, fmt.Errorf("web archive %q not preloaded", path)
	}
	data := archives.Get(filepath.Base(path))
	if data.Type() != js.TypeObject || !data.InstanceOf(js.Global().Get("Uint8Array")) {
		return nil, fmt.Errorf("missing web archive %q", path)
	}
	return openArchive(webSource{data}, int64(data.Length()), key)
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
