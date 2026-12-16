package automation

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"

	cameraData "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"kaijuengine.com/matrix"
)

func TestProductionCameraVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	studioSDK(t)
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, `local s=kaiju.stage.current()
 local rig=s:create("entity",{position=vec3(1,2,3)})
 s:create("camera",{name="Main",parent=rig,position=vec3(0,19,18),rotation=vec3(-44,0,0),
     fields={Type=1,Width=24,Height=14.55,FitViewport=true,NearPlane=.05,FarPlane=250}})`)
	var transform matrix.Transform
	transform.SetupRawTransform()
	transform.SetPosition(matrix.Vec3{1, 21, 21})
	transform.SetRotation(matrix.Vec3{-44, 0, 0})
	settings := cameraData.NewCameraDataBinding()
	settings.Type, settings.Width, settings.Height, settings.FitViewport = cameraData.CameraTypeOrthographic, 24, 14.55, true
	settings.NearPlane, settings.FarPlane = .05, 250
	for _, size := range [][2]int{{1280, 720}, {1024, 768}} {
		w, height := size[0], size[1]
		raw, _ := json.Marshal(Args{"target": "production", "camera": "Main", "width": w, "height": height, "settle": 0})
		r, err := h(t.Context(), "capture", raw)
		if err != nil {
			t.Fatal(err)
		}
		var got struct{ View, Projection matrix.Mat4 }
		data, _ := json.Marshal(r.Data.(Args)["camera"])
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatal(err)
		}
		want := settings.NewCamera(&transform, float32(w), float32(height))
		if got.View != want.View() || got.Projection != want.Projection() {
			t.Fatalf("production camera at %dx%d = %v, want %v %v", w, height, got, want.View(), want.Projection())
		}
	}
}

func TestRenderDiagnosticsVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	t.Setenv("KAIJU_RAY_TRACING", "")
	studioSDK(t)
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	// Probe from an empty, raster-only project. Extension advertisement
	// alone cannot guarantee either a ray device or a successful dispatch.
	run(t, h, `local r=kaiju.render
 local c=r.capabilities{}
 assert(not c.probe and not c.deviceRequested and not c.dispatched)
 local p=r.capabilities{probe=true}
 assert(p.probe and p.deviceRequested and not p.dispatched)
 assert(p.deviceEnabled or p.fallbackReason~="")
 assert(not r.settings().effective.rayTracing.enabled)`)
	run(t, h, `kaiju.stage.current():create("cube",{name="Block"})`)
	run(t, h, `local report=kaiju.render.regression{frames=3,width=256,height=144,settle=2,baseline={gpuP95MS=0}}
 assert(not report.passed and report.frames==3 and report.checks.gpuP95MS.delta>0)`)
	run(t, h, `local r=kaiju.render
 local poses={{eye={2,1,3},lookAt={0,0,0},hold=3},{eye={-2,1,-3},lookAt={0,0,0},hold=2}}
 local t=r.traverse{width=256,height=144,poses=poses,settle=0,budgets={accelerationBytes=0,recordMaxMS=0}}
 assert(#t.samples==5 and t.samples[3].pose==1 and t.samples[4].pose==2)
 assert(not t.budgetPassed and #t.violations==1 and t.violations[1]=="recordMaxMS")
 assert(t.metrics.missedDispatches==5 and t.metrics.gpuP95MS>0)
 local c=r.compare{width=256,height=144,poses=poses,before={shadows={distance=123}},
     after={rayTracing={quality="advanced",backend="query"}},maxRMSE=255}
 assert(c.passed and c.image.rmse>=0 and c.before.profile.distance==123)
 assert(c.after.profile.distance==r.settings().effective.distance)
 assert(c.after.profile.rayTracing.backend=="query" and not r.settings().effective.rayTracing.enabled)
 assert(c.after.capabilities.activeBackend=="query" or c.after.capabilities.fallbackReason~="")
 assert(c.delta.recordMaxMS==c.after.metrics.recordMaxMS-c.before.metrics.recordMaxMS)`)
}

func TestRenderDiagnosticOptions(t *testing.T) {
	pose := Args{"eye": []any{1, 2, 3}, "lookAt": []any{0, 0, 0}}
	o, err := diagnosticsArgs("render.traverse", Args{"poses": []any{pose, Args{"eye": []any{3, 2, 1}, "lookAt": []any{0, 0, 0}, "hold": 5}}, "frames": 2, "budgets": Args{"recordMaxMS": 6}})
	if err != nil {
		t.Fatal(err)
	}
	p, n, err := o.shots(t.Context(), new(Document))
	if err != nil || n != 7 || len(p) != 2 || p[0].Hold != 2 || p[1].Hold != 5 || p[0].Eye[0] != 1 || p[1].Eye[0] != 3 {
		t.Fatal(p, n, err)
	}
	for _, a := range []Args{
		{}, {"poses": []any{}}, {"poses": []any{pose}, "camera": "Sun"},
		{"poses": []any{pose}, "frames": 241}, {"poses": []any{pose, pose}, "frames": 121},
		{"poses": []any{pose}, "settle": -1}, {"poses": []any{pose}, "width": 5000}, {"poses": []any{pose}, "unknown": 1},
		{"poses": []any{Args{"eye": []any{1, 2}, "lookAt": []any{0, 0, 0}}}},
		{"poses": []any{Args{"camera": "Missing"}}}, {"poses": []any{Args{"camera": "A", "hold": 0}}},
		{"poses": []any{Args{"eye": []any{0, 1, 0}, "lookAt": []any{0, 0, 0}}}},
		{"poses": []any{pose}, "budgets": Args{"typo": 1}},
	} {
		x, err := diagnosticsArgs("render.traverse", a)
		if err == nil {
			_, _, err = x.shots(t.Context(), new(Document))
		}
		if err == nil {
			t.Errorf("accepted invalid request %v", a)
		}
	}
	if _, err := diagnosticsArgs("render.compare", Args{}); err == nil {
		t.Fatal("missing after")
	}
	if _, err := diagnosticsArgs("render.compare", Args{"after": Args{"preset": "balanced"}, "maxRMSE": 256}); err == nil {
		t.Fatal("bad image threshold")
	}
	if _, err := diagnosticsArgs("render.profile", Args{"after": Args{"preset": "balanced"}}); err == nil {
		t.Fatal("comparison patch in profile")
	}
}

func TestCompareReports(t *testing.T) {
	encode := func(w int, v uint8) []byte {
		img := image.NewRGBA(image.Rect(0, 0, w, 1))
		img.SetRGBA(0, 0, color.RGBA{v, v, v, 255})
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	a, b := encode(1, 0), encode(1, 12)
	base := Args{"metrics": Args{"gpuMeanMS": 4.}}
	after := Args{"metrics": Args{"gpuMeanMS": 3.}, "budgetPassed": true}
	tolerance := 12.
	r, err := compareReports(base, after, a, b, &tolerance)
	if err != nil || r["passed"] != true || r["delta"].(Args)["gpuMeanMS"] != -1. || r["image"].(Args)["changedPixels"] != 1 || r["image"].(Args)["rmse"] != 12. {
		t.Fatal(r, err)
	}
	tolerance = 11.99
	if r, err = compareReports(base, after, a, b, &tolerance); err != nil || r["passed"] != false {
		t.Fatal("ignored image threshold", r, err)
	}
	after["budgetPassed"] = false
	if r, err = compareReports(base, after, a, a, nil); err != nil || r["passed"] != false {
		t.Fatal("ignored performance budget", r, err)
	}
	if _, err := compareReports(base, after, a, encode(2, 0), nil); err == nil {
		t.Fatal("accepted mismatched images")
	}
	if _, err := compareReports(base, after, a, nil, nil); err == nil {
		t.Fatal("accepted missing image")
	}
}
