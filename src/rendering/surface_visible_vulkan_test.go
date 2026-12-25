//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import "testing"

func TestVisibleHiddenBlocker(t *testing.T) {
	view := newRenderView(RenderViewOptions{}, 0)
	inst := &latticeInstance{}
	group := DrawInstanceGroup{
		Mesh:             &Mesh{sky: testChartScene().scene.objects[0].mesh},
		MaterialInstance: &Material{},
		Instances:        []DrawInstance{inst},
	}
	state := group.viewStateForView(view)
	if state.visibleCount != 0 {
		t.Fatal("wall should be out of view")
	}
	var c surfaceCapture
	c.addVisible(&group, view)
	if c.failure == "" {
		t.Fatal("ignored active unlit wall")
	}
	inst.Base().deactivated = true
	c.begin()
	c.addVisible(&group, view)
	if c.failure != "" || len(c.objects) != 0 {
		t.Fatal("inactive wall blocked the solver")
	}
	inst.Base().deactivated = false
	group.Layer = RenderLayerUI
	c.addVisible(&group, view)
	if c.failure != "" {
		t.Fatal("included UI in transport")
	}
	group.Layer = RenderLayerWorld
	hidden := []ShaderDraw{{instanceGroups: []DrawInstanceGroup{group}}}
	var v surfaceVisible
	v.orderDraws(RenderViewFrame{}, RenderLayerWorld, hidden, []*Material{group.MaterialInstance}, []bool{false})
	if v.failed == "" {
		t.Fatal("culled draw bypassed pipeline proof")
	}
	hidden[0].instanceGroups[0].destroyed = true
	v.orderDraws(RenderViewFrame{}, RenderLayerWorld, hidden, []*Material{group.MaterialInstance}, []bool{false})
	if v.failed != "" {
		t.Fatal("destroyed draw still blocks publication")
	}
}
