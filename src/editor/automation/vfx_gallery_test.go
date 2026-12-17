package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"strings"
	"testing"

	"kaijuengine.com/vfx"
)

func TestVFXThumbnailFramesShortTriggeredEffect(t *testing.T) {
	data := []byte(`{"version":1,"name":"Flash","layers":[{"name":"Glow","capacity":4,
		"lifetime":[0.2,0.2],"offset":[30,12,0],"events":[{"on":"trigger","name":"flash","count":1}],
		"appearance":{"shape":"glow","color":["#ff3300"],"size":[0.25]}}]}`)
	raw, err := RenderVFXThumbnail(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
		t.Fatalf("unexpected thumbnail size %v", img.Bounds())
	}
	r, _, b, _ := img.At(64, 64).RGBA()
	if r <= b || r < 0x6000 {
		t.Fatalf("expected the red flash centered in frame, red=%d blue=%d", r, b)
	}
}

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

func TestVFXGallerySheetPlayback(t *testing.T) {
	for _, tc := range []struct {
		name, emission string
		playback       GalleryPlayback
	}{
		{"burst", `"events":[{"on":"trigger","name":"release","count":3}]`, GalleryPlayback{Trigger: "release"}},
		{"trail", `"ratePerUnit":10`, GalleryPlayback{Moving: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			blue := `{"version":1,"name":"Test","layers":[{"name":"Glow","capacity":64,"lifetime":[2,2],` + tc.emission + `,
				"appearance":{"shape":"glow","color":["#00ffff"],"size":[0.25]}}]}`
			red := strings.Replace(blue, "#00ffff", "#ff3300", 1)
			frame, err := tc.playback.RenderSheet(t.Context(), []byte(blue), nil, []float64{.5}, 0, "night")
			if err != nil || frame.Span <= 0 {
				t.Fatal("thumbnail missing bounds", frame.Span, err)
			}
			times := []float64{.25, .5, .75}
			paired, err := tc.playback.RenderSheet(t.Context(), []byte(blue), []byte(red), times, 0, "night")
			if err != nil || paired.Span <= 0 || paired.Comparison.MaxError <= 0 {
				t.Fatal("missing visual difference", paired.Comparison, err)
			}
			// Exercise both replay paths even with identical artwork.
			same, err := tc.playback.RenderSheet(t.Context(), []byte(blue), []byte(blue+" "), times, 0, "night")
			if err != nil || same.Comparison.MaxError != 0 || same.Comparison.MaxMotionError != 0 {
				t.Fatal("replay inputs differ", same.Comparison, err)
			}
		})
	}
	p := GalleryPlayback{Trigger: "release"}
	if _, err := p.RenderSheet(t.Context(), vfx.CampfireSource(), nil, []float64{1}, 0, "night"); err == nil || !strings.Contains(err.Error(), "release") {
		t.Fatal("incompatible trigger should explain missing comparison", err)
	}
}

func TestVFXVariationCapturePlayback(t *testing.T) {
	_, project := contentProject(t)
	h := Session("headless", project, Permissions{}).Handler()
	run(t, h, `local f=kaiju.vfx
 f.create{source={version=1,name="Signal",layers={{name="Pulse",capacity=32,lifetime={2,2},
   events={{on="trigger",name="release",count=3}},
   appearance={shape="glow",color={"#ffffff"},size={0.2}}
 }}}}
 f.preview{time=.5,moving=true,trigger="release"}`)
	run(t, h, `local f=kaiju.vfx; f.current(); f.variation{name="Copy"}`)
	r := run(t, h, `kaiju.render.capture{target="vfx",autoFrame=true,width=256,height=128,
 times={.25,.5},columns=2,temporal={compare="Copy"}}`)
	frames := r.Data.(Args)["capture"].(Args)["frames"].([]Args)
	if len(frames) != 4 {
		t.Fatal("expected two pairs", frames)
	}
	for _, frame := range frames {
		if frame["trigger"] != "release" || frame["moving"] != true || frame["visible"] != 3 {
			t.Fatal("variation replay differs", frame)
		}
	}
	r = run(t, h, `kaiju.render.capture{target="vfx",variation="Copy",time=.5,moving=false,trigger=""}`)
	frame := r.Data.(Args)["capture"].(Args)["frames"].([]Args)[0]
	if frame["trigger"] != "" || frame["moving"] != false || frame["visible"] != 0 {
		t.Fatal("explicit clears ignored", frame)
	}
}
