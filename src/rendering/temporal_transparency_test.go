package rendering

import (
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
)

func TestTemporalTransparency(t *testing.T) {
	raw, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/passes/transparent.renderpass")
	if err != nil {
		t.Fatal(err)
	}
	data, err := NewRenderPassData(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	for i := range data.AttachmentDescriptions {
		if a := &data.AttachmentDescriptions[i]; a.Format == detectDepthFormatKey {
			a.Format = "D32Sfloat"
		}
	}
	pass := RenderPass{construction: data.Compile(&GPUDevice{}), textures: make([]Texture, 2)}
	r := &pass.textures[1]
	r.Key, r.Width, r.Height, r.Format = "transparent.reveal", 640, 360, gpu_types.FormatR16Sfloat
	frame := newRenderViewFrame(newRenderView(RenderViewOptions{TemporalAA: true}, 0))
	taa := gpuTemporal{width: r.Width, height: r.Height}
	jitter := func() {
		u := GlobalShaderData{View: matrix.Mat4Identity(), Projection: matrix.Mat4Identity()}
		taa.jitter(frame, &u)
	}
	jitter()
	taa.recorded = true
	taa.submitted()
	jitter()
	if !taa.stationary() {
		t.Fatal("opaque view lost stationary accumulation")
	}
	taa.captureReveal(&pass)
	if taa.reveal != r || taa.stationary() {
		t.Fatal("transparent draw did not switch to per-pixel history rejection")
	}
	taa.submitted()
	jitter()
	if taa.reveal != nil || taa.stationary() {
		t.Fatal("departure must use history tags without sampling a stale reveal texture")
	}
	taa.submitted()
	jitter()
	if !taa.stationary() {
		t.Fatal("stationary accumulation did not resume after departure")
	}
	r.Width--
	taa.captureReveal(&pass)
	if taa.reveal != nil {
		t.Fatal("accepted a mismatched reveal extent")
	}
	r.Width++
	pass.construction.AttachmentDescriptions[1].Image.Usage &^= gpu_types.ImageUsageSampledBit
	taa.captureReveal(&pass)
	if taa.reveal != nil {
		t.Fatal("accepted an unsampleable reveal attachment")
	}
}

func TestStationaryGlassUsesDisplaySamples(t *testing.T) {
	group := rigidGroup()
	group.MaterialInstance.Shader.data.Fragment = "basic_transparent_basic.frag.spv"
	tex := &Texture{}
	group.MaterialInstance.Textures = []*Texture{tex}
	group.AddInstance(newTestDrawInstance())
	view := newRenderViewFrame(newRenderView(RenderViewOptions{TemporalAA: true}, 0))
	group.CaptureDataForView(LightsForRender{}, view)
	state := group.viewStateForView(view.Key())
	// Upscaling records the reveal binding before the display resolve.
	taa := gpuTemporal{active: true, hadReveal: true, reveal: &Texture{}}
	taa.push.raster = 320 | 180<<16
	taa.push.valid = 2 | 16
	m := &taa.glass
	check := func(still bool) {
		t.Helper()
		m.reset()
		m.capture(&group, state)
		if m.still() != still || taa.stationary() != still {
			t.Fatalf("expected stationary glass %t, got %+v", still, m)
		}
		m.previous = m.current
	}
	check(false)
	check(true)
	tex.contentRevision++
	check(false)
	check(true)
	group.MaterialInstance.Shader.data.Vertex = "wind.vert.spv"
	check(false)
	check(false)
}
