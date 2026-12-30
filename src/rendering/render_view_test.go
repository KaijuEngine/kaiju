/******************************************************************************/
/* render_view_test.go                                                        */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"testing"

	"kaijuengine.com/rendering/gpu_types"
)

func TestSmallWorldTargetRaster(t *testing.T) {
	v := RenderViewFrame{Options: RenderViewOptions{Target: &RenderTarget{}, LayerMask: RenderLayerWorld}}
	v.Options.Sky.Exposure = 1
	v.Options.Lighting.Post.BypassPasses = true
	v.Options.Lighting.Debug = "off"
	if w, h, ok := v.targetRaster(128, 96, 1280, 720); !ok || w != 512 || h != 384 {
		t.Fatalf("unexpected world raster %d x %d, active %v", w, h, ok)
	}
	for _, change := range []func(*RenderViewOptions){
		func(o *RenderViewOptions) { o.Target = nil },
		func(o *RenderViewOptions) { o.UIIsolation = true },
		func(o *RenderViewOptions) { o.LayerMask |= RenderLayerUI },
		func(o *RenderViewOptions) { o.TemporalAA = true },
		func(o *RenderViewOptions) { o.Lighting.RayTracing.Enabled = true },
		func(o *RenderViewOptions) { o.Lighting.Post.BypassPasses = false },
		func(o *RenderViewOptions) { o.Lighting.Post.Enabled = true; o.Lighting.Post.AutoExposure = true },
		func(o *RenderViewOptions) { o.Lighting.Debug = "cascades" },
	} {
		other := v
		change(&other.Options)
		if _, _, ok := other.targetRaster(128, 96, 1280, 720); ok {
			t.Fatal("incompatible view used a partial raster")
		}
	}
	if _, _, ok := v.targetRaster(128, 192, 1280, 720); ok {
		t.Fatal("raster exceeds shared attachment")
	}
}

func TestRenderViewManagerSortsDeterministically(t *testing.T) {
	manager := NewRenderViewManager(RenderViewOptions{
		Name:      DefaultRenderViewName,
		LayerMask: RenderLayerWorld,
		Sort:      10,
	})
	mustCreateRenderView(t, &manager, RenderViewOptions{Name: "same-b", Sort: 2})
	mustCreateRenderView(t, &manager, RenderViewOptions{Name: "first", Sort: -1})
	mustCreateRenderView(t, &manager, RenderViewOptions{Name: "same-a", Sort: 2})

	views := manager.Views()
	names := make([]string, len(views))
	for i := range views {
		names[i] = views[i].Name()
	}
	want := []string{"first", "same-a", "same-b", DefaultRenderViewName}
	if len(names) != len(want) {
		t.Fatalf("view count = %d, want %d: %v", len(names), len(want), names)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("view order = %v, want %v", names, want)
		}
	}
}

func TestRenderViewLayerMaskSelectsMatchingDrawingGroups(t *testing.T) {
	rp := &RenderPass{}
	mat := &Material{renderPass: rp, Instances: make(map[MaterialInstanceKey]*Material), Textures: []*Texture{{Key: "t"}}}
	mesh := NewMesh("mesh", testVerts(), []uint32{0, 1})
	drawings := NewDrawings()
	drawings.AddDrawing(Drawing{Material: mat, Mesh: mesh, ShaderData: newTestDrawInstance()})
	drawings.AddDrawing(Drawing{Material: mat, Mesh: mesh, ShaderData: newTestDrawInstance(), Layer: RenderLayerUI})
	drawings.AddDrawing(Drawing{Material: mat, Mesh: mesh, ShaderData: newTestDrawInstance(), Layer: RenderLayerEditor})
	drawings.PreparePending(0)

	view := newRenderView(RenderViewOptions{
		Name:      "editor-world",
		LayerMask: RenderLayerWorld | RenderLayerEditor,
	}, 0)
	groups := drawings.renderPassGroups[0].draws[0].Filter(view.MatchesGroup)
	if len(groups) != 2 {
		t.Fatalf("selected group count = %d, want 2", len(groups))
	}
	counts := map[RenderLayerMask]int{}
	for i := range groups {
		counts[groups[i].EffectiveLayer()] += len(groups[i].Instances)
	}
	if counts[RenderLayerWorld] != 1 || counts[RenderLayerEditor] != 1 {
		t.Fatalf("selected layer counts = %+v, want world/editor", counts)
	}
	if counts[RenderLayerUI] != 0 {
		t.Fatalf("UI layer should not be selected: %+v", counts)
	}
}

func TestRenderViewManagerCreatesImplicitDefaultView(t *testing.T) {
	manager := NewRenderViewManager()
	view, ok := manager.Default()
	if !ok {
		t.Fatalf("implicit default render view was not created")
	}
	if view.Name() != DefaultRenderViewName {
		t.Fatalf("default render view name = %q, want %q", view.Name(), DefaultRenderViewName)
	}
	if view.LayerMask() != RenderLayerAll {
		t.Fatalf("default layer mask = %v, want all", view.LayerMask())
	}
	if !view.Clear() {
		t.Fatalf("default render view should clear")
	}
}

func TestRenderViewsForDrawKeepsDefaultViewActive(t *testing.T) {
	manager := NewRenderViewManager(RenderViewOptions{
		Name:      DefaultRenderViewName,
		LayerMask: RenderLayerWorld,
	})
	other := mustCreateRenderView(t, &manager, RenderViewOptions{Name: "offscreen"})
	defaultView, _ := manager.Default()
	selected := renderViewsForDraw([]RenderViewFrame{newRenderViewFrame(other), newRenderViewFrame(defaultView)})
	if len(selected) != 1 || selected[0].View != defaultView {
		t.Fatalf("selected views = %v, want only default view", selected)
	}
}

func TestRenderViewsForDrawPlacesTargetsBeforeDefault(t *testing.T) {
	target := mustCreateRenderTarget(t, RenderTargetOptions{
		Name:   "viewport",
		Width:  320,
		Height: 200,
	})
	manager := NewRenderViewManager(RenderViewOptions{
		Name:      DefaultRenderViewName,
		LayerMask: RenderLayerAll,
	})
	targetView := mustCreateRenderView(t, &manager, RenderViewOptions{
		Name:      "viewport",
		Target:    target,
		LayerMask: RenderLayerWorld,
		Sort:      10,
	})
	defaultView, _ := manager.Default()
	selected := renderViewsForDraw(manager.FrameViews())
	if len(selected) != 2 {
		t.Fatalf("selected view count = %d, want 2", len(selected))
	}
	if selected[0].View != targetView || selected[1].View != defaultView {
		t.Fatalf("selected view order = %v, want target then default", selected)
	}
}

func TestDisabledRenderViewsAreSkippedForDraw(t *testing.T) {
	target := mustCreateRenderTarget(t, RenderTargetOptions{
		Name:   "viewport",
		Width:  320,
		Height: 200,
	})
	manager := NewRenderViewManager(RenderViewOptions{
		Name:      DefaultRenderViewName,
		LayerMask: RenderLayerAll,
	})
	targetView := mustCreateRenderView(t, &manager, RenderViewOptions{
		Name:      "viewport",
		Target:    target,
		LayerMask: RenderLayerWorld,
		Sort:      -10,
	})
	targetView.SetEnabled(false)
	defaultView, _ := manager.Default()

	selected := renderViewsForDraw(manager.FrameViews())
	if len(selected) != 1 || selected[0].View != defaultView {
		t.Fatalf("selected views = %v, want only enabled default view", selected)
	}
}

func TestDisabledDefaultRenderViewDoesNotCreateImplicitFallback(t *testing.T) {
	manager := NewRenderViewManager(RenderViewOptions{
		Name:      DefaultRenderViewName,
		LayerMask: RenderLayerAll,
	})
	defaultView, _ := manager.Default()
	defaultView.SetEnabled(false)

	selected := renderViewsForDraw(manager.FrameViews())
	if len(selected) != 0 {
		t.Fatalf("selected views = %v, want no draw views for disabled default", selected)
	}
}

func TestRenderViewFrameSnapshotsOptions(t *testing.T) {
	view := newRenderView(RenderViewOptions{
		Name:      "snapshot",
		LayerMask: RenderLayerWorld,
		Sort:      5,
	}, 0)
	frame := newRenderViewFrame(view)

	view.setOptions(RenderViewOptions{
		Name:      "snapshot",
		LayerMask: RenderLayerUI,
		Sort:      9,
	})

	if frame.LayerMask() != RenderLayerWorld || frame.Sort() != 5 {
		t.Fatalf("frame changed with live view mutation: layer=%v sort=%d", frame.LayerMask(), frame.Sort())
	}
}

func TestRenderViewFrameSnapshotsEnabledState(t *testing.T) {
	view := newRenderView(RenderViewOptions{Name: "snapshot"}, 0)
	frame := newRenderViewFrame(view)
	view.SetEnabled(false)
	if !frame.IsEnabled() {
		t.Fatalf("frame enabled state changed with live view mutation")
	}
	if view.Enabled() {
		t.Fatalf("live view should be disabled")
	}
}

func TestRetiredTargetSkippedAfterFrameCapture(t *testing.T) {
	targets := NewRenderTargetManager()
	target, err := targets.Create(RenderTargetOptions{Name: "comparison", Width: 64, Height: 64})
	if err != nil {
		t.Fatal(err)
	}
	views := NewRenderViewManager()
	mustCreateRenderView(t, &views, RenderViewOptions{Name: "comparison", Target: target})
	frames := views.FrameViews()
	if err := targets.Destroy("comparison"); err != nil {
		t.Fatal(err)
	}
	targets.ProcessPending(nil)
	for _, view := range renderViewsForDraw(frames) {
		if view.Target() == target {
			t.Fatal("draw still refers to retired target")
		}
	}
	for view := range renderViewsForGlobalUniforms(frames) {
		if view.Target() == target {
			t.Fatal("uniforms still refer to retired target")
		}
	}
}

func TestRenderViewDestroyMarksViewDestroyedAndRemovesIt(t *testing.T) {
	manager := NewRenderViewManager()
	view := mustCreateRenderView(t, &manager, RenderViewOptions{Name: "preview"})
	if err := manager.Destroy("preview"); err != nil {
		t.Fatalf("Destroy returned error: %v", err)
	}
	if !view.Destroyed() {
		t.Fatalf("destroyed view was not marked destroyed")
	}
	if _, ok := manager.View("preview"); ok {
		t.Fatalf("destroyed view remained in manager lookup")
	}
	for _, candidate := range manager.Views() {
		if candidate == view {
			t.Fatalf("destroyed view remained in sorted view list")
		}
	}
}

func TestRenderViewProcessPendingDestroysDrawGroupViewState(t *testing.T) {
	manager := NewRenderViewManager()
	view := mustCreateRenderView(t, &manager, RenderViewOptions{Name: "preview"})
	rp := &RenderPass{}
	mat := &Material{renderPass: rp, Instances: make(map[MaterialInstanceKey]*Material), Textures: []*Texture{{Key: "t"}}}
	mesh := NewMesh("mesh", testVerts(), []uint32{0, 1})
	drawings := NewDrawings()
	drawings.AddDrawing(Drawing{Material: mat, Mesh: mesh, ShaderData: newTestDrawInstance()})
	drawings.PreparePending(0)

	group := &drawings.renderPassGroups[0].draws[0].instanceGroups[0]
	group.viewStateForView(view)
	if _, ok := group.viewStates[view]; !ok {
		t.Fatalf("test setup did not create view state")
	}
	if err := manager.Destroy("preview"); err != nil {
		t.Fatalf("Destroy returned error: %v", err)
	}
	manager.ProcessPending(nil, &drawings)
	if _, ok := group.viewStates[view]; ok {
		t.Fatalf("pending view cleanup left draw group view state behind")
	}
}

func TestDestroyRenderViewResourcesDefersGlobalUniformsAfterViewDescriptors(t *testing.T) {
	view := newRenderView(RenderViewOptions{Name: "preview"}, 0)
	rp := &RenderPass{}
	mat := &Material{renderPass: rp, Instances: make(map[MaterialInstanceKey]*Material), Textures: []*Texture{{Key: "t"}}}
	mesh := NewMesh("mesh", testVerts(), []uint32{0, 1})
	drawings := NewDrawings()
	drawings.AddDrawing(Drawing{Material: mat, Mesh: mesh, ShaderData: newTestDrawInstance()})
	drawings.PreparePending(0)

	group := &drawings.renderPassGroups[0].draws[0].instanceGroups[0]
	state := group.viewStateForView(view)
	state.descriptorPool = testDescriptorPoolHandle(10)
	state.descriptorSets[0] = testDescriptorSetHandle(11)

	device := &GPUDevice{
		globalUniforms: map[*RenderView]*globalUniformBufferSet{
			view: {
				buffers: [maxFramesInFlight]gpu_types.Buffer{testBufferHandle(12)},
				memory:  [maxFramesInFlight]gpu_types.DeviceMemory{testMemoryHandle(13)},
			},
		},
	}
	destroyRenderViewResources(view, device, &drawings)

	if _, ok := group.viewStates[view]; ok {
		t.Fatalf("destroyed render view state remained on draw group")
	}
	if _, ok := device.globalUniforms[view]; ok {
		t.Fatalf("destroyed render view global uniforms remained in device map")
	}
	trash := device.LogicalDevice.bufferTrash.trash
	if len(trash) != 2 {
		t.Fatalf("trash count = %d, want descriptor and global uniform entries: %+v", len(trash), trash)
	}
	descriptorDelay, globalDelay := -1, -1
	for i := range trash {
		if trash[i].pool.IsValid() {
			descriptorDelay = trash[i].delay
		} else if trash[i].buffers[0].IsValid() {
			globalDelay = trash[i].delay
		}
	}
	if descriptorDelay != maxFramesInFlight {
		t.Fatalf("descriptor trash delay = %d, want %d", descriptorDelay, maxFramesInFlight)
	}
	if globalDelay != maxFramesInFlight+1 {
		t.Fatalf("global uniform trash delay = %d, want %d", globalDelay, maxFramesInFlight+1)
	}
}

func mustCreateRenderView(t *testing.T, manager *RenderViewManager, options RenderViewOptions) *RenderView {
	t.Helper()
	view, err := manager.Create(options)
	if err != nil {
		t.Fatalf("Create(%q) returned error: %v", options.Name, err)
	}
	return view
}
