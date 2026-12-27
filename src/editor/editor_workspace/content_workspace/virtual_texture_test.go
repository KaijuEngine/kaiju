package content_workspace

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/rendering"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func TestVirtualTextureContentInspector(t *testing.T) {
	cache := content_database.New()
	w := newFocusWorkspace(t, &cache)
	src := filepath.Join(t.TempDir(), "Stone.1001.png")
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 145, 61))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, b.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(filepath.Dir(src), "Stone.1012.png")
	if err := os.WriteFile(other, b.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	ids := ImportPaths([]string{src, other}, w.pfs, w.cache)
	if len(ids) != 2 {
		t.Fatal(ids)
	}
	id := ids[0]
	if first, _ := cache.Read(id); !first.CanSetUDIM() {
		id = ids[1]
	}
	images := &editor_embedded_content.EditorContent{Pfs: w.pfs}
	images.SetProjectContentIndex(cache.List())
	*w.Host.TextureCache() = rendering.NewTextureCache(nil, images)
	w.addContentBatch(ids)
	w.focusContent(id)
	w.Host.SetSimulationPaused(true)
	picker := w.el("virtualTextureMode").UI.ToSelect()
	if !w.el("virtualTextureSettings").UI.IsActive() || picker.Value() != "off" {
		t.Fatal("expected streaming disabled by default", picker.Value())
	}
	for _, mode := range []string{"srgb", "udim-srgb", "off"} {
		picker.PickOptionByLabel(mode)
		until := time.Now().Add(5 * time.Second)
		for w.cancelTextureBuild != nil && time.Now().Before(until) {
			w.Host.Update(1.0 / 60)
			time.Sleep(time.Millisecond)
		}
		cc, err := cache.Read(id)
		if w.cancelTextureBuild != nil || err != nil || picker.Value() != mode || cc.VirtualTextureMode() != mode {
			t.Fatal(mode, err, picker.Value(), cc.VirtualTextureMode(), w.el("virtualTextureStatus").InnerLabel().Text())
		}
		fresh := content_database.New()
		if err := fresh.Build(w.pfs); err != nil {
			t.Fatal(err)
		}
		disk, err := fresh.Read(id)
		if err != nil || disk.VirtualTextureMode() != mode {
			t.Fatal(mode, err)
		}
		images.SetProjectContentIndex(fresh.List())
		if mode == "off" {
			if images.VirtualTextureProduct(id) != "" {
				t.Fatal("stale product after disable")
			}
			continue
		}
		product, err := vt.OpenAsset(images, vt.AssetKey(id))
		cells := 1
		if mode == "udim-srgb" {
			cells = 2
		}
		if err != nil || product.Width != 145*cells || product.Height != 61*cells || product.Encoding != vt.SRGB {
			t.Fatal(err, w.el("virtualTextureStatus").InnerLabel().Text())
		}
		raw, err := images.Read(vt.AssetKey(cc.Path))
		if err != nil || !vt.IsProduct(raw) {
			t.Fatal("missing alias", err)
		}
	}
}
