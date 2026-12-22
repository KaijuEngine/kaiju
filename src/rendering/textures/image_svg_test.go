package textures

import (
	"fmt"
	"image"
	"sync"
	"testing"
)

func TestSVGTextureCache(t *testing.T) {
	c := rasterCache{entries: make(map[svgKey]*svgEntry)}
	raw := []byte("\ufeff  <!-- logo -->" + `<s:svg xmlns:s="http://www.w3.org/2000/svg" viewBox="0 0 2 1"><s:rect width="2" height="1" fill="#abcdef"/></s:svg>`)
	if !IsSVG(raw) || InferFileFormat("id", raw) != FileFormatSVG {
		t.Fatal("no format match")
	}
	var wg sync.WaitGroup
	var got [12]*image.NRGBA
	for i := range got {
		wg.Go(func() {
			img, err := c.get(raw, 0, 0)
			if err != nil {
				t.Error(err)
			}
			got[i] = img
		})
	}
	wg.Wait()
	for _, img := range got {
		if img == nil || img != got[0] || img.Pix[0] != 0xab {
			t.Fatal("expected one shared raster")
		}
	}
	if c.lru.Len() != 1 || c.bytes != 8 {
		t.Fatal("cache accounting", c.lru.Len(), c.bytes)
	}
	for i := range 260 {
		if _, err := c.get([]byte(fmt.Sprintf(`<svg width="1" height="1"><title>%d</title></svg>`, i)), 0, 0); err != nil {
			t.Fatal(err)
		}
	}
	if len(c.entries) != 256 || c.bytes != 1024 {
		t.Fatal("unbounded cache", len(c.entries), c.bytes)
	}
	if _, err := c.get([]byte("<svg>"), 0, 0); err == nil || len(c.entries) != 256 {
		t.Fatal("retained invalid source")
	}
	if data, err := ReadImage(raw, "asset-key"); err != nil || data.Width != 2 || data.Height != 1 || data.Mem[0] != 0xab {
		t.Fatal(data, err)
	}
}
