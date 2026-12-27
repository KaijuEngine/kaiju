//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import "testing"

func TestD3D12LocalShadowBackoff(t *testing.T) {
	view := newRenderViewFrame(newRenderView(RenderViewOptions{}, 0))
	f := newLocalShadowFixture(1, LightTypeSpot)
	f.grid.hasShadowCaster = true
	state := &globalUniformBufferSet{localSources: f.lights, localGrid: f.grid}
	state.localShadows.retryFrames = 2
	d := &Drawings{plan: []passStep{{shadow: true}}, renderPassGroups: []RenderPassGroup{{layers: RenderLayerWorld}}}
	b := &direct3D{}
	// Simulate a small static grid already uploaded by the previous frame.
	b.local.needsUpload(state.localGrid.Words)
	if err := b.prepareLocalLighting(d, state, view, &GlobalShaderData{}); err != nil {
		t.Fatal(err)
	}
	if state.localShadows.retryFrames != 1 || b.local.current != nil || state.localGrid.Record(0)[27] != 0 {
		t.Fatal("D3D12 planned raster faces while waiting to retry the atlas")
	}
}

func TestD3D12LocalLightUploadReuse(t *testing.T) {
	var l directLocalLighting
	words := make([]uint32, localLightHeaderWords+localLightRecordWords)
	check := func(reason string) {
		t.Helper()
		if !l.needsUpload(words) || l.needsUpload(words) {
			t.Fatal(reason)
		}
	}
	check("first view")
	words[8] = 1
	check("directional mask changed in place")
	words[len(words)-1] = 100
	check("shadow offset changed")
	l.invalidate()
	check("submission failed")
	for _, other := range [][]uint32{words[:localLightHeaderWords], nil, make([]uint32, len(l.small)+1)} {
		if !l.needsUpload(other) {
			t.Fatal("second view must replace the first")
		}
		check("stale data reused across views")
	}
}
