package rendering

import (
	"testing"

	"kaijuengine.com/build"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	vk "kaijuengine.com/rendering/vulkan"
)

// Form the reference hierarchy directly from original pixels, independently
// of the shader's iterative reduction and offsets.
func referenceDepth(width, height int, pixels []float32) []depthInterval {
	var result []depthInterval
	for span := 2; ; span *= 2 {
		for y := 0; y < height; y += span {
			for x := 0; x < width; x += span {
				d := depthInterval{1, 0}
				for j := y; j < min(y+span, height); j++ {
					for i := x; i < min(x+span, width); i++ {
						z := pixels[j*width+i]
						d.low, d.high = min(d.low, z), max(d.high, z)
					}
				}
				result = append(result, d)
			}
		}
		if span >= max(width, height) {
			return result
		}
	}
}

func TestDepthPyramidOcclusion(t *testing.T) {
	clip := matrix.Mat4Identity()
	for _, size := range [][2]int{{1, 1}, {1, 13}, {7, 5}, {8, 8}, {19, 11}} {
		w, h := size[0], size[1]
		pixels := make([]float32, w*h)
		for i := range pixels {
			pixels[i] = .25
		}
		limits := referenceDepth(w, h, pixels)
		if len(limits) != depthPyramidElements(w, h) {
			t.Fatalf("incorrect storage for %dx%d", w, h)
		}
		if !depthOccluded(limits, w, h, matrix.Vec3{0, 0, .7}, .1, clip, false) {
			t.Fatalf("fully covered bounds survived at %dx%d", w, h)
		}
		for _, c := range []matrix.Vec3{{0, 0, .35001}, {0, 0, .09}, {0, 0, .94}, {.95, 0, .5}, {matrix.Inf(1), 0, .5}} {
			if depthOccluded(limits, w, h, c, .1, clip, false) {
				t.Fatalf("unsafe rejection of %v", c)
			}
		}
		// Even one clear pixel at a projected corner must prevent rejection.
		for i := range pixels {
			pixels[i] = 1
			c := matrix.Vec3{(matrix.Float(i%w)+.5)*2/matrix.Float(w) - 1, (matrix.Float(i/w)+.5)*2/matrix.Float(h) - 1, .7}
			if depthOccluded(referenceDepth(w, h, pixels), w, h, c, 0, clip, false) {
				t.Fatalf("dropped clear edge at %dx%d, pixel %d", w, h, i)
			}
			pixels[i] = .25
		}
	}
}

func TestCurrentDepthView(t *testing.T) {
	cam := cameras.NewStandardCamera(641, 359, 641, 359, matrix.Vec3Backward())
	snapshot := cameras.NewSnapshotCamera(cam)
	v := newRenderViewFrame(newRenderView(RenderViewOptions{Camera: snapshot, TemporalAA: true}, 0))
	if _, ok := depthViewKey(v, 641, 359, false); ok {
		t.Fatal("jittered view accepted previous-frame depth")
	}
	if _, ok := rasterDepthKey(v, 641, 359, false); !ok {
		t.Fatal("jittered view cannot use current-frame depth")
	}
	for _, mode := range []GeometryViewMode{GeometryOriginal, GeometryClusters} {
		v.View.SetGeometryView(mode)
		if _, ok := rasterDepthKey(v, 641, 359, false); ok {
			t.Fatal("comparison mode used depth rejection")
		}
	}
	v.View.SetGeometryView(GeometryShaded)
	v.Options.ViewMode = RenderViewModeWireframe
	if _, ok := rasterDepthKey(v, 641, 359, false); ok {
		t.Fatal("wireframe view used depth rejection")
	}
	v.Options.ViewMode = RenderViewModeNormal
	v.Options.Name = "other"
	if _, ok := rasterDepthKey(v, 641, 359, false); ok {
		t.Fatal("secondary view used the main depth attachment")
	}
}

func TestStageRootDepth(t *testing.T) {
	cam := cameras.NewStandardCamera(1088, 754, 1088, 754, matrix.Vec3Backward())
	v := newRenderViewFrame(newRenderView(RenderViewOptions{
		Name: "stage-main", Camera: cameras.NewSnapshotCamera(cam),
		Target: &RenderTarget{}, viewport: &viewportState{},
	}, 0))
	if v.stageRootDepth() != build.Editor {
		t.Fatal("unexpected Stage depth selection")
	}
	if _, ok := depthViewKey(v, 1088, 754, false); ok {
		t.Fatal("target accepted as main camera history")
	}
	for _, reversed := range []bool{false, true} {
		key, ok := opaqueDepthKey(v, 1088, 754, reversed)
		if !ok || key.view != v.View || key.reversedZ != reversed {
			t.Fatal("current Stage depth lost its view or depth convention")
		}
	}
	for _, change := range []func(*RenderViewOptions){
		func(o *RenderViewOptions) { o.Name = "stage-top" },
		func(o *RenderViewOptions) { o.Target = nil },
		func(o *RenderViewOptions) { o.viewport = nil },
		func(o *RenderViewOptions) { o.NativeUI = true },
		func(o *RenderViewOptions) { o.UIIsolation = true },
	} {
		other := v
		change(&other.Options)
		if other.stageRootDepth() {
			t.Fatal("non-Stage target selected for root depth")
		}
	}
	v.View.SetGeometryFrozen(true)
	if _, ok := opaqueDepthKey(v, 1088, 754, false); ok {
		t.Fatal("frozen selection used depth rejection")
	}
}

func TestSceneRasterExtent(t *testing.T) {
	full := vk.Extent2D{Width: 1898, Height: 1072}
	u := globalUniformBufferSet{raster: [2]int{1088, 754}}
	if u.sceneRasterExtent(full) != full {
		t.Fatal("used pane size for a full attachment draw")
	}
	u.temporal = &gpuTemporal{active: true}
	u.temporal.push.raster = 754<<16 | 1088
	if got := u.sceneRasterExtent(full); got.Width != 1088 || got.Height != 754 {
		t.Fatalf("temporal extent = %v", got)
	}
	u.targetSubrect = true
	u.raster = [2]int{725, 503}
	if got := u.sceneRasterExtent(full); got.Width != 725 || got.Height != 503 {
		t.Fatalf("direct Stage extent = %v", got)
	}
}

func TestDepthPyramidActiveRaster(t *testing.T) {
	attachment := depthKey{width: 1280, height: 720, reversedZ: true}
	for _, size := range []vk.Extent2D{{Width: 640, Height: 360}, {Width: 833, Height: 469}} {
		key := attachment
		if !key.useRaster(vk.Rect2D{Extent: size}, size) || key.width != int(size.Width) || key.height != int(size.Height) {
			t.Fatalf("depth pyramid uses %dx%d for raster %v", key.width, key.height, size)
		}
		if key.packedWidth() != size.Width|1<<31 {
			t.Fatal("active raster lost the reversed-Z flag")
		}
	}
	for _, area := range []vk.Rect2D{
		{},
		{Extent: vk.Extent2D{Width: 1281, Height: 720}},
		{Extent: vk.Extent2D{Width: 1280, Height: 721}},
		{Offset: vk.Offset2D{X: 1}, Extent: vk.Extent2D{Width: 640, Height: 360}},
	} {
		key := attachment
		if key.useRaster(area, area.Extent) || key != attachment {
			t.Fatalf("accepted unsupported render area %v", area)
		}
	}
	key := attachment
	if key.useRaster(vk.Rect2D{Extent: vk.Extent2D{Width: 640, Height: 360}}, vk.Extent2D{Width: 960, Height: 540}) {
		t.Fatal("accepted a pyramid extent different from the render area")
	}
}

func TestDepthPyramidHistory(t *testing.T) {
	g := &GPUDevice{}
	g.LogicalDevice.SwapChain.Extent = matrix.Vec2i{640, 360}
	cam := cameras.NewStandardCamera(640, 360, 640, 360, matrix.Vec3Backward())
	snapshot := &cameras.SnapshotCamera{}
	snapshot.Capture(cam)
	v := newRenderViewFrame(newRenderView(RenderViewOptions{Camera: snapshot}, 0))
	p := &g.geometry.depthPyramid
	f := &p.frames[0]
	f.key, _ = depthViewKey(v, 640, 360, g.reversedZ)
	f.block = &geometryBlock{}
	f.recorded = true
	p.static = true
	p.beginFrame(g)
	if g.depthHistory(v) != nil {
		t.Fatal("unsubmitted history reused")
	}
	f.recorded = true
	p.submitted(g)
	if g.depthHistory(v) != nil {
		t.Fatal("history reused before fence")
	}
	p.beginFrame(g)
	if g.depthHistory(v) != f {
		t.Fatal("valid stationary history missing")
	}
	// A fullscreen resolution can change without moving the camera,
	// resizing the window, or switching on temporal antialiasing.
	u := &globalUniformBufferSet{temporal: &gpuTemporal{width: 640, height: 360}}
	g.globalUniforms = map[*RenderView]*globalUniformBufferSet{v.Key(): u}
	frame := v
	frame.SceneSize.X, frame.SceneSize.Y = 320, 180
	u.temporal.jitter(frame, &GlobalShaderData{ScreenSize: matrix.Vec2{640, 360}})
	if !u.temporal.upscaling() || g.depthHistory(frame) != nil {
		t.Fatal("reduced spatial raster accepted full-size depth history")
	}
	u.temporal = nil
	if g.depthHistory(v) != f {
		t.Fatal("native view lost stationary history")
	}
	v.View.SetGeometryView(GeometryOriginal)
	if g.depthHistory(v) != nil || g.depthBinding() != f {
		t.Fatal("original topology must not use shaded depth")
	}
	v.View.SetGeometryView(GeometryShaded)
	v.View.SetGeometryFrozen(true)
	if g.depthHistory(v) != nil {
		t.Fatal("frozen geometry reused history")
	}
	v.View.SetGeometryFrozen(false)
	if n := testing.AllocsPerRun(100, func() { g.depthHistory(v) }); n != 0 {
		t.Fatalf("history lookup allocated %g times", n)
	}
	p.static = false
	if g.depthHistory(v) != nil {
		t.Fatal("accepted dynamic scene history")
	}
	p.static = true
	g.LogicalDevice.SwapChain.Extent[0]++
	if g.depthHistory(v) != nil {
		t.Fatal("accepted stale dimensions")
	}
	g.LogicalDevice.SwapChain.Extent[0]--
	cam.SetPosition(matrix.Vec3{0, 3, 4})
	snapshot.Capture(cam)
	if g.depthHistory(v) != nil {
		t.Fatal("accepted moved camera")
	}
	p.frames[1].submitted = true
	p.invalidate()
	if g.depthBinding() != nil || p.frames[1].submitted {
		t.Fatal("occluder changes must also invalidate pending slots")
	}
}
