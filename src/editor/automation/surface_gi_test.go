package automation

import (
	"runtime"
	"testing"

	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

func TestSurfaceGIProductionStartup(t *testing.T) {
	for _, orders := range []int{0, 1, 16} {
		r := productionRequest{Profile: lighting.Default().Default}
		r.Profile.SurfaceGI = r.Profile.SurfaceGI.WithOrders(orders)
		r.Profile.SurfaceGI.Temporal = orders == 16
		cfg, err := r.previewLighting()
		if err != nil {
			t.Fatal(err)
		}
		assets := &previewAssets{config: cfg}
		if !assets.Exists(lighting.AssetKey) {
			t.Fatal("missing startup profile")
		}
		raw, err := assets.Read(lighting.AssetKey)
		if err != nil {
			t.Fatal(err)
		}
		got, err := lighting.Decode(raw)
		if err != nil || got.Resolve("", runtime.GOOS) != r.Profile ||
			got.RequiresSurfaceGI(runtime.GOOS) != (orders > 0) {
			t.Fatal("wrong production startup profile", orders, err)
		}
	}
	bad := productionRequest{Profile: lighting.Default().Default}
	bad.Profile.SurfaceGI = bad.Profile.SurfaceGI.WithOrders(2)
	if _, err := bad.previewLighting(); err == nil {
		t.Fatal("worker accepted invalid draft")
	}
}

func TestSurfaceGIReport(t *testing.T) {
	if r := SurfaceGIReport(nil); r["available"] != false || r["active"] != false {
		t.Fatal("missing view", r)
	}
	s := rendering.SurfaceGIStats{}
	g := lighting.SurfaceGI{}
	if r := surfaceReport(g, s); r["active"] != false || r["fallback"] != "" {
		t.Fatal("disabled field", r)
	}
	g = g.WithOrders(1)
	if r := surfaceReport(g, s); r["active"] != false || r["fallback"] == "" {
		t.Fatal("unrecorded field", r)
	}
	s = rendering.SurfaceGIStats{Applied: g, Orders: 1, Sites: 56, Updates: 1, Skipped: 3, GPUBytes: 78}
	if r := surfaceReport(g, s); r["active"] != true || r["lights"] != 0 ||
		r["skipped"] != 3 || r["gpuBytes"] != 78 || r["requested"] != g {
		t.Fatal("unlit field", r)
	}
	if r := surfaceReport(g.WithOrders(16), s); r["active"] != false || r["fallback"] == "" {
		t.Fatal("stale orders", r)
	}
	s.Fallback = "allocation failed"
	if r := surfaceReport(g, s); r["active"] != false || r["fallback"] != s.Fallback {
		t.Fatal("field error suppressed", r)
	}
}

func TestSurfaceGIReportSameOrders(t *testing.T) {
	g := lighting.SurfaceGI{Version: lighting.SurfaceGIVersion, Orders: 16}
	s := rendering.SurfaceGIStats{Applied: g, Orders: 16, Sites: 56, Updates: 1}
	for _, flag := range []*bool{&g.Temporal, &g.GuideOpenings, &g.IndirectOnly} {
		*flag = true
		for _, reason := range []string{"", "allocation failed"} {
			s.Fallback = reason
			if got := SurfaceGIFallback(g, s); got == "" || got == "allocation failed" {
				t.Fatal("accepted stale field", g, got)
			}
			if r := surfaceReport(g, s); r["active"] != false || r["sites"] != 0 || r["requested"] != g {
				t.Fatal("stale counters", r)
			}
		}
		*flag = false
	}
	if r := surfaceReport(lighting.SurfaceGI{}, s); r["fallback"] != "" || r["sites"] != 0 {
		t.Fatal("stale disabled view", r)
	}
}
