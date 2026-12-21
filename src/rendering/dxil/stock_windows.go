//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package dxil

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"sync"
)

//go:embed stock.dxilpack
var stock []byte

type archive struct {
	reader *zip.Reader
	names  map[string]string
}

// Keep compressed shaders cold when the process uses Vulkan.
var openStock = sync.OnceValue(func() archive {
	r, err := zip.NewReader(bytes.NewReader(stock), int64(len(stock)))
	if err != nil {
		return archive{}
	}
	index, err := fs.ReadFile(r, "index.json")
	var names map[string]string
	if err != nil || json.Unmarshal(index, &names) != nil {
		return archive{}
	}
	return archive{r, names}
})

func (a archive) read(id string) []byte {
	if a.reader == nil || id == "" {
		return nil
	}
	code, err := fs.ReadFile(a.reader, id)
	if err != nil {
		return nil
	}
	return code
}

// Lookup returns stock DXIL for the exact SPIR-V bytes, or nil on a miss.
func Lookup(spv []byte) []byte {
	return openStock().read(fmt.Sprintf("%x", sha256.Sum256(spv)))
}

// LookupName is for internal passes referencing a stock SPIR-V filename
// directly. Regular shader assets should use Lookup for stale-data checks.
func LookupName(name string) []byte {
	a := openStock()
	return a.read(a.names[name])
}
