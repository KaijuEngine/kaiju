package rendering

import (
	"encoding/binary"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
)

func shaderMotionGroup() DrawInstanceGroup {
	g := rigidGroup()
	g.MaterialInstance.Shader.data.Vertex = "wind.vert.spv"
	g.MaterialInstance.Shader.data.InstanceLayout = modelRecord("vec3", "float")
	g.MaterialInstance.motionVariant = &Material{Shader: NewShader(ShaderDataCompiled{
		Vertex: "wind_motion.vert.spv", LayoutGroups: []ShaderLayoutGroup{{Type: "Vertex"}},
	})}
	g.AddInstance(newTestDrawInstance())
	return g
}

func TestShaderMotionCaptureAndPacking(t *testing.T) {
	g := shaderMotionGroup()
	view := newRenderViewFrame(newRenderView(RenderViewOptions{TemporalAA: true}, 0))
	state := g.viewStateForView(view.Key())
	var m rigidMotionFrame
	capture := func(time matrix.Float, value uint32, history bool) {
		m.reset()
		m.custom.pending.camera = matrix.Vec4{1, 2, 3, time}
		g.CaptureDataForView(LightsForRender{}, view)
		raw := state.frameData.raw[mat4Size:]
		binary.NativeEndian.PutUint32(raw, value)
		binary.NativeEndian.PutUint32(raw[12:], value+1)
		m.capture(&g, state, history)
		clear(raw)
	}
	capture(7, 11, false)
	m.submitted()
	capture(8, 11, true)
	if m.hasChanges() {
		t.Fatal("a clock unused by displacement triggered a motion draw")
	}
	capture(9, 22, true) // discard this recording
	capture(10, 31, true)
	c := &m.custom
	if !m.hasChanges() || len(c.draws) != 1 || len(c.batches) != 1 || g.Mesh.deformPositions != nil {
		t.Fatal("expected a programmable draw without CPU vertex tracking")
	}
	// Five camera words, two header words, two records of six words each.
	const size = 19 * 16
	if c.uploadSize(size) != size || c.uploadSize(size-1) != 0 {
		t.Fatal("incorrect programmable motion storage limit")
	}
	vp := matrix.Mat4Identity()
	dst := make([]byte, size)
	c.pack(dst, vp)
	if *(*matrix.Mat4)(unsafe.Pointer(&dst[0])) != vp || *(*matrix.Vec4)(unsafe.Pointer(&dst[64])) != (matrix.Vec4{1, 2, 3, 7}) {
		t.Fatal("previous camera or time came from a discarded recording")
	}
	for at, want := range map[int]uint32{80: 7, 84: 13, 88: 0, 92: 0, 96: 0, 11 * 16: 31, 11*16 + 12: 0, 12 * 16: 32, 17 * 16: 11, 17*16 + 12: 0, 18 * 16: 12} {
		if got := binary.NativeEndian.Uint32(dst[at:]); got != want {
			t.Fatalf("word at byte %d = %d, want %d", at, got, want)
		}
	}
	m.submitted()
	g.MaterialInstance.motionVariant.motionTime = true
	capture(11, 31, true)
	if len(c.draws) != 1 || len(c.draws[0].previous.record) == 0 {
		t.Fatal("time-only displacement lost the previous pose")
	}
	m.submitted()
	if n := testing.AllocsPerRun(100, func() {
		capture(c.previous.camera[3]+1, 31, true)
		c.pack(dst, vp)
		m.submitted()
	}); n != 0 {
		t.Fatalf("steady state allocated %g times", n)
	}
}

func TestShaderMotionFreshAndViewInputs(t *testing.T) {
	g := shaderMotionGroup()
	motion := g.MaterialInstance.motionVariant
	motion.motionView = true
	view := newRenderViewFrame(newRenderView(RenderViewOptions{TemporalAA: true}, 0))
	g.CaptureDataForView(LightsForRender{}, view)
	state := g.viewStateForView(view.Key())
	var m rigidMotionFrame
	capture := func(x matrix.Float, fresh bool) {
		t.Helper()
		m.custom.pending.camera[0] = x
		m.capture(&g, state, true)
		if len(m.custom.draws) != 1 || (len(m.custom.draws[0].previous.record) == 0) != fresh {
			t.Fatalf("expected one shader draw with fresh=%t", fresh)
		}
		m.submitted()
	}
	capture(1, true)
	capture(2, false)
	g.Mesh.geometryRevision++
	capture(2, true)
	motion.Shader.data.LayoutGroups = []ShaderLayoutGroup{{Type: "Vertex", SHA256: "recompiled"}}
	capture(2, true)
	state.geometry.culled = true
	m.capture(&g, state, true)
	if !m.hasChanges() || len(m.custom.draws) > 0 {
		t.Fatal("departure did not invalidate stationary history")
	}
	m.submitted()
	state.geometry.culled = false
	capture(2, true)
}
