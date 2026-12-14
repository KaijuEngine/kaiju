package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"

	"kaijuengine.com/automation/mcp"
)

func TestVFXShotBudget(t *testing.T) {
	w := workspace{fx: effectSession{live: true}}
	shots := []any{Args{"label": "original"}, Args{"label": "incomplete"}, Args{"label": "invisible"}, Args{"label": "match"}}
	capture := func(ctx context.Context, a Args) (mcp.Result, error) {
		img := image.NewRGBA(image.Rect(0, 0, 1, 1))
		img.Set(0, 0, color.White)
		ns, dropped := int64(3_000_000), 0
		switch a["label"] {
		case "incomplete":
			ns, dropped = 100_000, 1
		case "invisible":
			ns = 200_000
			img.Set(0, 0, color.Black)
		case "match":
			ns = 1_500_000
		}
		frame := Args{"gpu": Args{"frame": Args{"p50Ns": ns}, "droppedPasses": dropped}}
		return encodeSheet(ctx, img, Args{"frames": []Args{frame}})
	}
	for _, budget := range []float64{1, 2, 4} {
		args := Args{"width": 4, "height": 1, "columns": 4, "time": 1, "shots": shots, "profileFrames": 4, "gpuBudgetMs": budget, "maxError": 0.01}
		r, err := w.directVFX(t.Context(), args, capture)
		if err != nil {
			t.Fatal(err)
		}
		meta := r.Data.(Args)
		if budget == 1 {
			if meta["matched"] != false || meta["recommendedShot"] != nil {
				t.Fatal(meta)
			}
		} else if meta["recommendedShot"] != 4 || meta["gpuFrameMs"] != 1.5 {
			t.Fatal(meta)
		}
	}
}

func TestVFXDirection(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	script, err := os.ReadFile("../../../docs/examples/automation/vfx-direction.lua")
	if err != nil {
		t.Fatal(err)
	}
	res := run(t, h, string(script))
	sheet := res.Data.(Args)["capture"].(Args)
	frames := sheet["frames"].([]Args)
	if len(frames) != 6 || frames[0]["rmse"] != 0.0 || frames[1]["rmse"] == 0.0 || frames[4]["label"] != "Above" || sheet["bounds"] == nil {
		t.Fatal(sheet)
	}
	run(t, h, `local fx=kaiju.vfx
 local d=fx.current()
 assert(d.time==2.2 and next(d.overrides)==nil)
 fx.patch{layer="Fireflies",set={rate=12}}
 fx.variation{name="Sparse"}`)
	r := run(t, h, `kaiju.render.capture{target="vfx",time=1,autoFrame=true,
 shots={{label="Original"},{variation="Sparse"},{label="Repeat"}}}`)
	frames = r.Data.(Args)["capture"].(Args)["frames"].([]Args)
	if frames[1]["rmse"] == 0.0 || frames[2]["rmse"] != 0.0 {
		t.Fatal(frames)
	}
	for _, bad := range []string{
		`"shots":[]`, `"shots":[{"bad":1}]`, `"shots":[{"variation":"absent"}]`, `"shots":[{"yaw":361}]`, `"shots":[{"label":"x"}],"profileFrames":1`,
		`"autoFrame":true,"span":2`, `"autoFrame":"yes"`, `"flipbook":{"frames":3,"duration":1},"columns":2`,
		`"flipbook":{"frames":4,"blend":1,"duration":1}`, `"flipbook":{"frames":4,"duration":1,"unknown":1}`,
		`"flipbook":{"frames":4,"duration":0.02}`, `"pitch":90`, `"studio":"typo"`, `"shots":[{"time":1}],"gpuBudgetMs":1`,
	} {
		if _, err := h(t.Context(), "capture", json.RawMessage(`{"target":"vfx",`+bad+`}`)); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	run(t, h, `local f=kaiju.vfx;assert(f.current().time==2.2 and f.inspect{layer="Fireflies"}.layer.rate==120)`)
	opt, err := os.ReadFile("../../../docs/examples/automation/vfx-optimize.lua")
	if err != nil {
		t.Fatal(err)
	}
	candidate := run(t, h, string(opt))
	if len(candidate.PNG) == 0 {
		t.Fatalf("missing optimization comparison: %v", candidate.Data)
	}
	run(t, h, `local f=kaiju.vfx
 f.current()
 assert(f.inspect{layer="Fireflies"}.layer.rate==120)
 assert(f.inspect{variation="Fewer fireflies",layer="Fireflies"}.layer.rate<120)`)
}

func TestVFXFlipbook(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	script, err := os.ReadFile("../../../docs/examples/automation/vfx-flipbook.lua")
	if err != nil {
		t.Fatal(err)
	}
	sheet := run(t, h, string(script))
	capture := sheet.Data.(Args)["capture"].(Args)
	if capture["flipbook"].(Args)["cellWidth"] != 256 || len(capture["frames"].([]Args)) != 16 {
		t.Fatal(capture)
	}
	gen := func(blend string) []byte {
		return run(t, h, `kaiju.render.capture{target="vfx",transparent=true,width=128,height=128,columns=2,
 flipbook={start=2,duration=1,frames=4,blend=`+blend+`}}`).PNG
	}
	a, err := decodeSheet(gen("0"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := decodeSheet(gen("1"))
	if err != nil {
		t.Fatal(err)
	}
	if a.Pix[3] != 0 || bytes.Equal(a.Pix, b.Pix) || !bytes.Equal(a.Pix[:a.Stride*64], b.Pix[:b.Stride*64]) {
		t.Fatal("expected transparent atlas with blended tail only")
	}
	if _, err = png.Decode(bytes.NewReader(sheet.PNG)); err != nil {
		t.Fatal(err)
	}
}

func TestVFXOptimize(t *testing.T) {
	for _, mode := range []string{"editor", "headless"} {
		t.Run(mode, func(t *testing.T) {
			_, o := contentProject(t)
			h := Session(mode, o, Permissions{}).Handler()
			run(t, h, `local f=kaiju.vfx
 local d=f.create{preset="campfire"}
 local a=f.optimize{layer="Smoke",times={1,2},maxInstances=1}
 assert(not a.changed and a.revision==d.revision)
 local b=f.optimize{layer="Smoke",times={1,2},maxError=1}
 assert(b.changed and b.rate>0 and b.instances<b.originalInstances and #b.trials==8)
 assert(b.revision==f.inspect().revision and f.inspect{layer="Smoke"}.layer.rate==b.rate)
 assert(f.source():find("builtin/smoke",1,true))`)
			if _, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"vfx.optimize"}`)); err == nil {
				t.Fatal("optimize mutates a private draft")
			}
		})
	}
}
