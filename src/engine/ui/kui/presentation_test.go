package kui

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/platform/windowing"
)

func TestPresentationSamplesAndRestoresLocalizedRichText(t *testing.T) {
	db := assets.NewMockDB(map[string][]byte{"test": []byte(`<kui version="1"><prop name="name" type="string"/><body key="root">
    <div key="box" id="line" style="opacity:0.7"><span key="a" id="a">{name}</span><span key="b">🇫🇷</span></div>
    <div key="portrait" id="face"><div key="a1"></div><div key="b1"></div></div></body></kui>`)})
	h := engine.NewHost("present", nil, db)
	h.Window = &windowing.Window{}
	m := &ui.Manager{Host: h}
	d, err := Load(m, "test", map[string]any{"name": "e\u0301👩🏻‍🚀"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Destroy()
	box, _ := d.GetElementById("line")
	box.UIPanel.SetCSSOpacity(.7)
	p := NewPresentation(d)
	for _, sample := range []struct {
		id, prop string
		v        float32
	}{
		{"line", "reveal", .3}, {"line", "opacity", .2}, {"face", "portrait", .9},
	} {
		if err = p.ApplyPresentation(sample.id, sample.prop, sample.v); err != nil {
			t.Fatal(err)
		}
	}
	if n := p.targets["line"].reveal.Len(); n != 3 {
		t.Fatalf("rich localized clusters %d", n)
	}
	if err = p.Complete("line"); err != nil {
		t.Fatal(err)
	}
	_ = p.ApplyPresentation("line", "reveal", .6)
	if !p.targets["line"].completed {
		t.Fatal("next frame undid completion")
	}
	_ = p.ApplyPresentation("line", "reveal", .2)
	if p.targets["line"].completed {
		t.Fatal("backward seek did not release completion")
	}
	p.Restore()
	if box.UIPanel.CSSOpacity() != .7 || len(p.targets) != 0 {
		t.Fatal("authored opacity changed", box.UIPanel.CSSOpacity())
	}
	for _, s := range [][2]string{{"missing", "reveal"}, {"line", "missing"}, {"face", "reveal"}, {"a", "portrait"}} {
		if p.ApplyPresentation(s[0], s[1], 0) == nil {
			t.Fatal(s)
		}
	}
	if p.ApplyPresentation("line", "reveal", 1.1) == nil {
		t.Fatal("overrun accepted")
	}
}
