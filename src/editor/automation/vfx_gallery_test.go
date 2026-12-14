package automation

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"kaijuengine.com/vfx"
)

func TestVFXGalleryShare(t *testing.T) {
	_, project := contentProject(t)
	p := &liveEffectPreview{Adapter: project}
	h := Session("editor", p, Permissions{}).Handler()
	run(t, h, `local f=kaiju.vfx
 f.create{recipe="builtin/campfire"}
 f.variation{name="Windy"}`)
	for _, script := range []string{
		`kaiju.vfx.share{name="Unknown"}`,
		`kaiju.vfx.share{name="Windy", revision="stale"}`,
		`kaiju.vfx.share{name="Windy", data="raw"}`,
		`kaiju.vfx.share{name="Windy"}; error("cancel")`,
	} {
		raw, _ := json.Marshal(Args{"script": script})
		if _, err := h(t.Context(), "execute", raw); err == nil || p.name != "" {
			t.Fatalf("unexpected share for %q: %v %s", script, err, p.name)
		}
	}
	run(t, h, `kaiju.vfx.share{name="Windy"}`)
	if p.name != "vfx.share" || p.opts["name"] != "Windy" || len(p.opts) != 2 {
		t.Fatal("expected only the named source snapshot")
	}
	if _, err := vfx.Parse(p.opts["data"].([]byte)); err != nil {
		t.Fatal(err)
	}
	run(t, h, `assert(#kaiju.vfx.variations()==1)`)
}

func TestVFXGallerySheet(t *testing.T) {
	a := vfx.CampfireSource()
	b, err := vfx.PresetSource("violet-ascension")
	if err != nil {
		t.Fatal(err)
	}
	times := []float64{.1, .5, 1, 1.5, 2, 2.5}
	same, err := RenderGallerySheet(t.Context(), a, a, times, 0, "night")
	if err != nil || same.Image.Rect.Dx() != 192*len(times) || same.Report.MaxChange <= 0 || same.Comparison.MaxError != 0 {
		t.Fatalf("sheet: %v, report: %+v", err, same.Report)
	}
	mixed, err := RenderGallerySheet(t.Context(), a, b, times, 90, "studio")
	if err != nil || mixed.Comparison.MaxError <= 0 || mixed.Comparison.MaxMotionError <= 0 {
		t.Fatalf("comparison: %v, report: %+v", err, mixed.Comparison)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := RenderGallerySheet(ctx, a, nil, times, 0, "night"); !errors.Is(err, context.Canceled) {
		t.Fatal("closing the gallery must stop outstanding work", err)
	}
}
