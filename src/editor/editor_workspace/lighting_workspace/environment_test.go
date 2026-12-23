package lighting_workspace

import (
	"bytes"
	"html/template"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

func TestCameraPassInspectorAdd(t *testing.T) {
	var p lighting.Post
	for i := range lighting.MaxCameraPasses {
		idx, err := addCameraPass(&p, "blur")
		if err != nil || idx != i || !p.Enabled || p.Validate() != nil {
			t.Fatal(i, err, p.Validate())
		}
	}
	before := p
	if _, err := addCameraPass(&p, "blur"); err == nil || before != p {
		t.Fatal("full stack replaced an existing pass")
	}
}

func TestLightingInspectorControls(t *testing.T) {
	p := lighting.Default().Default
	w := Workspace{slots: [3]int{3, 1, 1}}
	forms := w.environmentForms(&p)
	page, err := template.ParseFiles("../../editor_embedded_content/editor_content/editor/ui/workspace/lighting_workspace.go.html")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := page.Execute(&buf, map[string]any{"Shadows": numbers, "Sky": skyNumbers, "Forms": forms, "Passes": lighting.CameraStack{}, "Controls": matrix.Vec4{}}); err != nil {
		t.Fatal(err)
	}
	tree, err := html.Parse(&buf)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]map[string]string{}
	for n := range tree.Descendants() {
		a := map[string]string{}
		for _, attr := range n.Attr {
			a[attr.Key] = attr.Val
		}
		// Camera parameter rows take their titles from the active effect.
		if strings.Contains(" "+a["class"]+" ", " propertyRow ") &&
			!strings.HasPrefix(a["id"], "cameraControl") && strings.TrimSpace(a["title"]) == "" {
			var row strings.Builder
			_ = html.Render(&row, n)
			t.Errorf("missing Lighting row tooltip in %s", row.String())
		}
		if id := a["id"]; id != "" {
			if ids[id] != nil {
				t.Fatalf("duplicate id %q", id)
			}
			ids[id] = a
		}
	}
	for _, effect := range lighting.CameraEffects() {
		for _, c := range effect.Controls {
			if strings.TrimSpace(c.Help) == "" || c.Help == c.Label {
				t.Errorf("missing help for %s.%s", effect.Key, c.Key)
			}
		}
	}
	for i := range lighting.MaxCameraPasses {
		if ids["cameraPick"+strconv.Itoa(i)]["onclick"] != "cameraPass" || ids["cameraOn"+strconv.Itoa(i)]["onchange"] != "cameraPass" {
			t.Fatal("missing camera row", i)
		}
	}
	for i := range 4 {
		if ids["cameraValue"+strconv.Itoa(i)]["onchange"] != "cameraPass" {
			t.Fatal("missing pass parameter", i)
		}
	}
	bindings := map[string]any{}
	for _, panel := range forms {
		for _, suffix := range []string{"Panel", "Slot", "Tab", "Center"} {
			if panel.Slots == 0 && (suffix == "Slot" || suffix == "Center") {
				continue
			}
			if ids[panel.ID+suffix] == nil {
				t.Fatal(panel.ID + suffix)
			}
		}
		for _, f := range panel.Fields {
			if f.ID == "" {
				continue
			}
			bindings[f.ID] = f.value
			if f.Kind == "asset" {
				if ids[f.ID+"Path"] == nil || ids[f.ID+"State"] == nil {
					t.Fatal(f.ID)
				}
				continue
			}
			check := func(id string) {
				if ids[id]["onchange"] != "environment" || ids[id]["data-panel"] != panel.ID {
					t.Fatal(id)
				}
			}
			if f.Kind == "vector" {
				for i := range 3 {
					check(f.ID + strconv.Itoa(i))
				}
			} else {
				check(f.ID)
			}
		}
	}
	if bindings["localFog"] != &p.Atmosphere.Volumes[3].Center || bindings["local"] != &p.Reflections.Probes[1].Map ||
		bindings["localTint"] != &p.Post.Volumes[1].Tint || bindings["grade"] != &p.Post.LUT || bindings["world"] != &p.Reflections.Map {
		t.Fatal("wrong selected slot or import target")
	}
	if bindings["surfaceOrders"] != &p.SurfaceGI.Orders || bindings["surfaceTemporal"] != &p.SurfaceGI.Temporal ||
		bindings["surfaceGuide"] != &p.SurfaceGI.GuideOpenings || bindings["surfaceIndirect"] != &p.SurfaceGI.IndirectOnly ||
		p != lighting.Default().Default {
		t.Fatal("surface GI controls must bind to the selected profile without enabling it")
	}
	if bindings["rayEnabled"] != &p.RayTracing.Enabled || bindings["rayQuality"] != &p.RayTracing.Quality ||
		bindings["rayReflections"] != &p.RayTracing.Reflections || bindings["rayGI"] != &p.RayTracing.GlobalIllumination ||
		bindings["rayGIStrength"] != &p.RayTracing.GIStrength || bindings["rayIndirectSamples"] != &p.RayTracing.IndirectSamples ||
		bindings["rayAnimated"] != &p.RayTracing.Animated || bindings["rayLocal"] != &p.RayTracing.LocalShadows ||
		bindings["rayHistory"] != &p.RayTracing.HistoryWeight || bindings["rayMaxLights"] != &p.RayTracing.MaxLights {
		t.Fatal("ray tracing controls must edit the selected profile")
	}
}

func TestSurfaceGIInspectorStatus(t *testing.T) {
	g := lighting.SurfaceGI{Version: 1, Orders: 16}
	s := rendering.SurfaceGIStats{Applied: g, Sites: 4, Orders: 16, Updates: 2, Skipped: 1}
	if label := surfaceStatus(g, s); !strings.Contains(label, "4 sites") || !strings.Contains(label, "1 skipped") {
		t.Fatal(label)
	}
	s.Fallback = "unsupported placement"
	if label := surfaceStatus(g, s); !strings.Contains(label, s.Fallback) || strings.Contains(label, "4 sites") {
		t.Fatal(label)
	}
	g.IndirectOnly = true
	if label := surfaceStatus(g, s); strings.Contains(label, s.Fallback) || strings.Contains(label, "4 sites") {
		t.Fatal("stale inspector status", label)
	}
}

func TestRayTracingInspectorDefaults(t *testing.T) {
	medium, _ := lighting.RayTracingPreset("medium")
	medium.Enabled = false
	off, _ := lighting.RayTracingPreset("off")
	if editableRays(lighting.RayTracing{}) != medium || editableRays(off) != medium {
		t.Fatal("unconfigured and off should display medium values with tracing disabled")
	}
	high, _ := lighting.RayTracingPreset("high")
	high.Samples, high.Enabled = 7, false
	if editableRays(high) != high {
		t.Fatal("disabled profiles should retain custom settings")
	}
	legacy := high
	legacy.IndirectSamples, legacy.ReflectionDistance, legacy.ReflectionStrength = 0, 0, 0
	legacy.GIDistance, legacy.GIStrength, legacy.MaxRoughness = 0, 0, 0
	if legacy.Validate() != nil || editableRays(legacy) != high {
		t.Fatal("legacy profile should load with indirect controls off")
	}
}

func TestRayTracingFooter(t *testing.T) {
	stats := rendering.RayTracingStats{}
	if !strings.Contains(rayTiming(false, stats, nil), "raster") || !strings.Contains(rayTiming(true, stats, nil), "No ray tracing pass") {
		t.Fatal("indicate the difference between fallback and an idle device")
	}
	stats.Dispatched, stats.Instances, stats.LocalLights = true, 25, 2
	label := rayTiming(true, stats, []rendering.GPUPassTiming{
		{Name: "ray_build", Duration: time.Millisecond / 4},
		{Name: "ray_effects", Duration: 2 * time.Millisecond},
	})
	for _, expected := range []string{"25 instances", "2 local lights", "0.25 ms build", "2.00 ms effects"} {
		if !strings.Contains(label, expected) {
			t.Errorf("missing %q in %q", expected, label)
		}
	}
}
