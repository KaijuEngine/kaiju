package automation

import (
	"encoding/json"
	"os"
	"testing"

	"kaijuengine.com/editor/authoring/vfxreview"
)

func TestVFXTemporalCapture(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, `local f=kaiju.vfx
 assert(kaiju.supports("vfx.temporal"))
 f.create{preset="campfire"}
 f.preview{time=1.25}`)
	script, err := os.ReadFile("../../../docs/examples/automation/vfx-temporal.lua")
	if err != nil {
		t.Fatal(err)
	}
	r := run(t, h, string(script))
	meta := r.Data.(Args)["capture"].(Args)
	report := meta["temporal"].(vfxreview.Report)
	diff := meta["comparison"].(Args)["difference"].(vfxreview.Comparison)
	img, err := decodeSheet(r.PNG)
	if err != nil || img.Rect.Dx() != 1440 || img.Rect.Dy() != 560 || meta["rows"] != 2 || len(meta["frames"].([]Args)) != 12 || meta["bounds"] == nil || report.Loop || report.MaxChange <= 0 || len(report.Samples) != 6 || diff.MaxMotionError <= 0 || diff.MaxError <= 0 {
		t.Fatal(err, meta)
	}
	run(t, h, `local f=kaiju.vfx
 local original=f.current()
 assert(original.time==1.25 and f.inspect{layer="Flame tongues"}.layer.rate==84)
 assert(f.inspect{variation="Mobile",layer="Flame tongues"}.layer.rate==42)
 local x=f.optimize{layer="Smoke",times={1,1.1,1.2},maxError=1,maxMotionError=0}
 assert(not x.changed and x.trials[2].motionError>0)`)
	prime := run(t, h, `kaiju.render.capture{target="vfx",times={1,1.1,1.2},
 width=240,height=160,temporal={compare="Mobile"}}`)
	meta = prime.Data.(Args)["capture"].(Args)
	if meta["rows"] != 2 || meta["columns"] != 3 {
		t.Fatal("expected two complete rows", meta)
	}
	atlas := run(t, h, `kaiju.render.capture{target="vfx",width=240,height=240,columns=2,
 temporal={loop=true},flipbook={start=1,duration=1,frames=4,blend=2}}`)
	meta = atlas.Data.(Args)["capture"].(Args)
	got := meta["temporal"].(vfxreview.Report)
	img, err = decodeSheet(atlas.PNG)
	if err != nil {
		t.Fatal(err)
	}
	want, err := vfxreview.Analyze(t.Context(), sequenceCells(img, 2, 2, 4), []float64{1, 1.25, 1.5, 1.75}, true)
	if err != nil || got.SeamChange <= 0 || got.SeamChange != want.SeamChange || got.MaxFlicker != want.MaxFlicker {
		t.Fatal(got, want, err)
	}
	for _, args := range []string{
		`"temporal":true,"times":[1,2]`, `"temporal":{"bad":1},"times":[1,2]`, `"temporal":{"loop":"yes"},"times":[1,2]`,
		`"temporal":{},"times":[1]`, `"temporal":{},"times":[1,0.5]`, `"temporal":{},"times":[1,1.001]`, `"temporal":{},"shots":[{},{}]`,
		`"temporal":{"compare":"absent"},"times":[1,2]`, `"temporal":{"compare":"Mobile"},"times":[1,2],"height":201`,
		`"temporal":{"compare":"Mobile"},"flipbook":{"start":1,"duration":1,"frames":4}`,
	} {
		if _, err := h(t.Context(), "capture", json.RawMessage(`{"target":"vfx",`+args+`}`)); err == nil {
			t.Fatal("accepted", args)
		}
	}
}

func TestVFXBakeDraft(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, `local f=kaiju.vfx
 f.create{preset="campfire"}
 local master=f.patch{layer="Smoke",set={locked=true}}
 local smoke=f.inspect{layer="Smoke"}.layer.rate
 local variant=f.bake_platform{platform="handheld",revision=master.revision}
 assert(variant.capacity<master.capacity and f.inspect{layer="Smoke"}.layer.rate==smoke)
 assert(f.inspect{layer="Flame tongues"}.layer.rate==63)`)
	for _, script := range []string{
		`f.bake_platform{platform="handheld",revision="wrong"}`, `f.bake_platform{platform="invalid"}`,
		`f.bake_platform{platform="mobile",extra=true}`, `f.optimize{layer="Smoke",time=1,maxMotionError=0.1}`,
		`f.patch{layer="Smoke",set={locked=true}}; f.optimize{layer="Smoke",times={1,2}}`,
	} {
		args, _ := json.Marshal(Args{"script": `local f=kaiju.vfx;f.create{preset="campfire"};` + script})
		if _, err := h(t.Context(), "execute", args); err == nil {
			t.Fatal("accepted", script)
		}
	}
}
