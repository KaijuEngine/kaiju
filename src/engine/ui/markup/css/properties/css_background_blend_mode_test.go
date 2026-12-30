package properties

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

type backgroundDB struct {
	*assets.MockDatabase
	requested string
}

func (db *backgroundDB) TextureMeta(key string) string {
	db.requested = key
	return `{"nineSlice":{"left":2,"top":3,"right":2,"bottom":3}}`
}

func TestCSSImageColorOrderAndReset(t *testing.T) {
	db := &backgroundDB{MockDatabase: assets.NewMockDB(nil)}
	h := engine.NewHost("background", nil, db)
	h.Window = windowing.NewHeadless(800, 600)
	*h.TextureCache() = rendering.NewTextureCache(nil, db)
	if _, err := h.TextureCache().InsertRawTexture("plate", make([]byte, 8*8*4), 8, 8, textures.TextureFilterLinear); err != nil {
		t.Fatal(err)
	}
	m := &ui.Manager{Host: h}
	doc := document.DocumentFromHTMLStringWithMode(m, "<div></div><div></div>", "", nil, nil, true)
	t.Cleanup(doc.Destroy)
	panels := doc.GetElementsByTagName("div")
	if len(panels) != 2 {
		t.Fatal("missing test panels")
	}
	for i, e := range panels {
		p := e.UIPanel
		apply := func(prop document.CSSProperty, value string) {
			t.Helper()
			if err := prop.Process(p, e, style.ParseValues(value), h); err != nil {
				t.Fatalf("%s %s: %v", prop.Key(), value, err)
			}
		}
		if i == 0 {
			apply(BackgroundColor{}, "red")
		}
		apply(BackgroundImage{}, "url(plate)")
		apply(BackgroundBlendMode{}, "multiply")
		if i != 0 {
			apply(BackgroundColor{}, "red")
		}
		if db.requested != "plate" || !p.HasCSSBackgroundImage() || p.CSSBackgroundColor() != matrix.ColorRed() {
			t.Fatalf("background metadata or color lost for order %d", i)
		}
		apply(BackgroundColor{}, "#0000ff")
		if p.CSSBackgroundColor() != matrix.ColorBlue() {
			t.Fatal("hover did not update fill")
		}
		apply(BackgroundBlendMode{}, "normal")
		if err := (BackgroundBlendMode{}).Process(p, e, style.ParseValues("unknown"), h); err == nil {
			t.Fatal("accepted invalid blend mode")
		}
		apply(BackgroundColor{}, "unset")
		if p.CSSBackgroundColor().A() != 0 || p.Color() != matrix.ColorWhite() {
			t.Fatal("reset hid the image")
		}
		apply(BackgroundImage{}, "none")
		if p.HasCSSBackgroundImage() || p.Color().A() != 0 {
			t.Fatal("image survived reset")
		}
	}
}
