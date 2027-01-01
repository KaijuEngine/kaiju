package lighting_workspace

import (
	"os"
	"strings"
	"testing"
	"time"

	stats "kaijuengine.com/editor/virtual_texture_stats"
	"kaijuengine.com/localization"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

func TestLightingDiagnosticsAndCameraHelp(t *testing.T) {
	m, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	const asset = "Moss/{count} 20%"
	snapshot := stats.Read(nil)
	snapshot.Streaming[asset] = rendering.StreamingTextureStats{Width: 1024, Height: 512, Bytes: 2832}
	timing := rendering.GPUFrameTiming{Sequence: 1, Supported: true, Duration: time.Second / 60, Count: 1}
	timing.Passes[0] = rendering.GPUPassTiming{Name: "ray_indirect", Duration: time.Millisecond}
	for _, locale := range []string{"pt-PT", "fr-CA", "it", "de", "es"} {
		if err = m.SetLocale(locale); err != nil {
			t.Fatal(err)
		}
		for _, effect := range lighting.CameraEffects() {
			check := func(english string) {
				t.Helper()
				if got := lightingLabel(m, english); got == "" || got == english || strings.HasPrefix(got, "[") {
					t.Errorf("%s missing camera help %q", locale, english)
				}
			}
			check(effect.Help)
			for _, control := range effect.Controls {
				check(control.Help)
			}
			pass, err := lighting.NewCameraPass("test", effect.Key)
			if err != nil || pass.Effect != effect.Key {
				t.Fatal("camera effect keys must be stable")
			}
		}
		detail := cacheDetail(m, snapshot, "SVT "+asset)
		if !strings.Contains(detail, asset) || !strings.Contains(detail, "1024 × 512") || !strings.Contains(detail, "2832") || strings.Contains(detail, " resident · ") {
			t.Errorf("%s: %q", locale, detail)
		}
		r := giTiming(m, rendering.RayTracingCapabilities{SoftwareGI: true}, rendering.RayTracingStats{Dispatched: true, SoftwareGI: true, GlobalIllumination: true, GIQuality: "medium", SurfaceWidth: 320, SurfaceHeight: 180}, timing, 60)
		if !strings.Contains(r.grid, m.Text("editor.choices.medium")) || !strings.Contains(r.cost, "1.00 ms") || strings.Contains(r.cost, "of budget") {
			t.Errorf("%s: %+v", locale, r)
		}
		p := lighting.Profile{GITargetFPS: 1001}
		if err := p.Validate(); err == nil || !strings.Contains(profileDiagnostic(m, err.Error()), "1000") || strings.Contains(profileDiagnostic(m, err.Error()), "must be") {
			t.Errorf("untranslated GI validation for %s: %v", locale, err)
		}
		const issue = "17 excluded probes"
		if got := probeLabel(m, issue); got == issue || !strings.Contains(got, "17") {
			t.Errorf("%s: %q", locale, got)
		}
	}
}
