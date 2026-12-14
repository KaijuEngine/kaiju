package automation

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func TestVFXDiagnosticExamples(t *testing.T) {
	spell, err := os.ReadFile("../../../docs/examples/vfx/violet-ascension.vfx")
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{vfx.CampfireSource(), spell} {
		res, err := captureVFX(t.Context(), data, Args{"times": []any{0.5, 1.91, 2.4, 3.5}})
		if err != nil {
			t.Fatal(err)
		}
		for _, frame := range res.Data.(Args)["frames"].([]Args) {
			if frame["spriteRectPixels"].(int) == 0 {
				t.Errorf("blank frame %+v", frame)
			}
		}
	}
}

func TestVFXBuiltinFlipbookCapture(t *testing.T) {
	data := []byte(`{"version":1,"name":"Flame","layers":[{
		"name":"Flame","capacity":1,"lifetime":[1,1],"offset":[0,1,0],
		"emission":{"bursts":[{"count":1}]},
		"appearance":{"shape":"sprite","texture":"builtin/vfx/flame_turbulent",
			"flipbook":{"columns":4,"rows":4},"size":[2],"color":["#ffffff"]}
	}]}`)
	res, err := captureVFX(t.Context(), data, Args{"width": 192, "height": 64, "columns": 3, "times": []any{.95, 0, .95}, "span": 2})
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(res.PNG))
	if err != nil {
		t.Fatal(err)
	}
	different := 0
	for y := range 64 {
		for x := range 64 {
			if img.At(x, y) != img.At(x+128, y) {
				t.Fatal("repeated sample changed")
			}
			if img.At(x, y) != img.At(x+64, y) {
				different++
			}
		}
	}
	if different < 250 {
		t.Fatalf("only %d pixels changed between flipbook frames", different)
	}
}

func TestHelixCaptureAndProfile(t *testing.T) {
	data, err := os.ReadFile("../../../docs/examples/vfx/helix-conduit.vfx")
	if err != nil {
		t.Fatal(err)
	}
	v, err := profileVFX(t.Context(), data, Args{"time": 1})
	if err != nil {
		t.Fatal(err)
	}
	profile := v.(Args)
	helix := profile["layers"].([]Args)[2]
	if helix["live"] != 1 || helix["renderInstances"] != 96 || profile["dropped"] != uint64(0) {
		t.Fatal(profile)
	}
	bounds := helix["bounds"].(Args)
	if bounds["min"].(matrix.Vec3)[0] > -1.65 || bounds["max"].(matrix.Vec3)[0] < 1.65 {
		t.Fatal(bounds)
	}
	sheet, err := captureVFX(t.Context(), data, Args{"time": 1, "layer": "Ion helix"})
	if err != nil {
		t.Fatal(err)
	}
	if sheet.Data.(Args)["frames"].([]Args)[0]["spriteRectPixels"].(int) == 0 {
		t.Fatal("empty helix")
	}
}

const samplePulse = `{
  "name":"Pulse","version":1,
  "layers":[
    {"name":"Core","capacity":1,"lifetime":[0.5,0.5],"offset":[0,1,0],
     "emission":{"bursts":[{"count":3}]},
     "appearance":{"shape":"glow","color":["#ff0000"],"size":[1]}},
    {"name":"Flash","capacity":1,"lifetime":[1,1],"offset":[0,1,0],
     "emission":{"bursts":[{"time":0.25,"count":1}]},
     "appearance":{"shape":"glow","blend":"additive","color":["#0000ff"],"size":[1]}}
]}`

func TestVFXSampleIncludesFirstTickAndDroppedBirths(t *testing.T) {
	for _, tc := range []struct {
		seconds                    float64
		ticks, live, peak, visible int
	}{
		{0, 1, 1, 1, 1}, {.25, 16, 2, 2, 1}, {.5, 31, 1, 2, 0},
	} {
		v, err := profileVFX(t.Context(), []byte(samplePulse), Args{"time": tc.seconds, "layer": "Core"})
		if err != nil {
			t.Fatal(err)
		}
		profile := v.(Args)
		if profile["ticks"] != tc.ticks || profile["capacity"] != 2 || profile["live"] != tc.live ||
			profile["peakLive"] != tc.peak || profile["visible"] != tc.visible || profile["dropped"] != uint64(2) {
			t.Fatalf("time %v, unexpected sample %+v", tc.seconds, profile)
		}
		layers := profile["layers"].([]Args)
		if layers[0]["dropped"] != uint64(2) || layers[1]["dropped"] != uint64(0) ||
			layers[1]["visible"] != false || profile["cpuTotalNs"].(int64) < profile["cpuP95Ns"].(int64) {
			t.Fatalf("invalid layer or timing report %+v", profile)
		}
		if bounds, live := layers[0]["bounds"].(Args); live != (tc.visible > 0) ||
			live && (bounds["min"].(matrix.Vec3)[1] > .3 || bounds["max"].(matrix.Vec3)[1] < 1.7) {
			t.Fatalf("unexpected core bounds %+v", bounds)
		}
	}
}

func TestVFXDiagnosticSheet(t *testing.T) {
	// Sample out of chronological order, including a repeated tick.
	options := Args{"width": 128, "height": 128, "times": []any{.5, .25, 0, .5}, "columns": 2, "solo": []any{"Core", "Flash"}}
	res, err := captureVFX(t.Context(), []byte(samplePulse), options)
	if err != nil {
		t.Fatal(err)
	}
	frames := res.Data.(Args)["frames"].([]Args)
	for i, tick := range []int{30, 15, 0, 30} {
		if frames[i]["tick"] != tick {
			t.Fatalf("frame %d: %v", i, frames[i])
		}
	}
	img, err := png.Decode(bytes.NewReader(res.PNG))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 128, 128) {
		t.Fatal(img.Bounds())
	}
	for i, want := range [][2]bool{{false, true}, {true, true}, {true, false}, {false, true}} {
		r, g, b, _ := img.At(32+64*(i%2), 32+64*(i/2)).RGBA()
		if (r > 0x8000) != want[0] || (b > 0x8000) != want[1] || g > 0x8000 {
			t.Errorf("cell %d got %d,%d,%d", i, r, g, b)
		}
	}
}

func TestVFXDiagnosticSeedAndIsolation(t *testing.T) {
	draw := func(a Args) []byte {
		a["width"], a["height"] = 240, 160
		res, err := captureVFX(t.Context(), vfx.CampfireSource(), a)
		if err != nil {
			t.Fatal(err)
		}
		return res.PNG
	}
	only := draw(Args{"solo": "Smoke", "time": 1})
	if !bytes.Equal(only, draw(Args{"layer": "Smoke", "time": 1.001})) {
		t.Fatal("all sources for one tick must reproduce the same sample")
	}
	if bytes.Equal(only, draw(Args{"time": 1})) || bytes.Equal(only, draw(Args{"layer": "Smoke", "time": 2})) {
		t.Fatal("changing visible layers or time should change the image")
	}
}

func TestVFXSampleLimits(t *testing.T) {
	for _, opts := range []Args{
		{"width": 2049}, {"height": 0}, {"span": 0}, {"columns": 0}, {"columns": 3, "times": []any{1, 2}},
		{"time": 121}, {"times": []any{-1}}, {"time": 0, "times": []any{0}}, {"times": []any{}},
		{"times": []any{nil}}, {"times": make([]float64, 17)}, {"lookAt": []any{0, 0}},
		{"solo": "missing"}, {"layer": "Core", "solo": "Flash"}, {"moving": "yes"}, {"moving": nil},
		{"trigger": "missing"}, {"trigger": 12}, {"trigger": nil},
		{"parameters": nil}, {"parameters": []any{}}, {"parameters": Args{"unknown": 1}},
	} {
		if _, err := captureVFX(t.Context(), []byte(samplePulse), opts); err == nil {
			t.Fatalf("accepted %v", opts)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := profileVFX(ctx, []byte(samplePulse), nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := captureVFX(ctx, []byte(samplePulse), nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := profileVFX(t.Context(), []byte(samplePulse), Args{"times": []any{0, 1}}); err == nil {
		t.Fatal("expected one profile time")
	}
}
