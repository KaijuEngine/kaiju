package rendering

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
)

func TestMotionInstanceStride(t *testing.T) {
	var device GPUPhysicalDevice
	device.Properties.Limits.MinUniformBufferOffsetAlignment = 256
	for name, size := range map[string]uintptr{
		"rigid_motion":   unsafe.Sizeof(rigidMotionInstance{}),
		"skinned_motion": unsafe.Sizeof(matrix.Mat4{}),
	} {
		d := ShaderData{Name: name, Vertex: name + ".vert", VertexSpv: name + ".vert.spv"}
		if err := ReflectShader(&d, map[string][]byte{
			"Vertex": stockStage(t, d.Vertex), "Fragment": stockStage(t, "rigid_motion.frag"),
		}); err != nil {
			t.Fatal(err)
		}
		s := NewShader(d.Compile())
		s.DriverData.setup(&s.data)
		if got := device.instanceVertexStride(s); got != size {
			t.Fatalf("%s motion stride %d, upload stride %d", name, got, size)
		}
		if name == "skinned_motion" {
			buffers := s.data.DrawBuffers()
			if len(buffers) != 1 || buffers[0].Binding != jointBinding || buffers[0].Block.RuntimeStride != jointHeaderSize {
				t.Fatal("incompatible motion palette binding")
			}
		}
	}
}

func TestSkinnedMotionUpload(t *testing.T) {
	draws := []skinnedMotionDraw{
		{current: []matrix.Mat4{{1}, {2}}, previous: []matrix.Mat4{{3}, {4}}},
		{current: []matrix.Mat4{{5}}, fresh: true},
		{fresh: true},
	}
	const want = 3*jointHeaderSize + 8*mat4Size
	if skinnedMotionSize(draws, 0, uint32(want)) != want || skinnedMotionSize(draws, 0, uint32(want-1)) != 0 {
		t.Fatal("motion storage range limit ignored")
	}
	dst := make([]byte, want)
	vp := matrix.Mat4Identity()
	if n := testing.AllocsPerRun(100, func() { packSkinnedMotion(dst, draws, vp, &deformMotionFrame{}) }); n != 0 {
		t.Fatalf("motion packing allocated %g times", n)
	}
	// Three headers, three previous camera matrices, then the two poses
	// for the first character and one pose for the new character.
	for i, v := range []uint32{15, 2, 23, 0, 31, 1, 0, 0, 35, 0, 0, 0} {
		if got := binary.NativeEndian.Uint32(dst[4*i:]); got != v {
			t.Fatalf("header word %d = %d, want %d", i, got, v)
		}
	}
	for i, v := range []matrix.Mat4{vp, {}, {}, {1}, {2}, {3}, {4}, {5}} {
		at := 3*jointHeaderSize + i*mat4Size
		if got := *(*matrix.Mat4)(unsafe.Pointer(&dst[at])); got != v {
			t.Fatalf("motion matrix %d = %v, want %v", i, got, v)
		}
	}
}

func skinnedMotionGroup(t *testing.T, shader string, sizes ...int) DrawInstanceGroup {
	t.Helper()
	raw, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/shaders/" + shader + ".shader")
	if err != nil {
		t.Fatal(err)
	}
	var data ShaderData
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	group := rigidGroup()
	group.instanceSize = int(ShaderBaseDataSize)
	group.MaterialInstance.Shader.data = data.Compile()
	for _, size := range sizes {
		inst := &jointTestInstance{ShaderDataBase: NewShaderDataBase()}
		inst.jointTransforms = make([]matrix.Mat4, size)
		for j := range inst.jointTransforms {
			inst.jointTransforms[j] = matrix.Mat4Identity()
		}
		group.AddInstance(inst)
	}
	return group
}

func TestSkinnedMotionTracksSubmittedPalettes(t *testing.T) {
	group := skinnedMotionGroup(t, "pbr_skinned", 1, 256)
	a, b := group.Instances[0].(*jointTestInstance), group.Instances[1].(*jointTestInstance)
	view := newRenderViewFrame(newRenderView(RenderViewOptions{TemporalAA: true}, 0))
	state := group.viewStateForView(view.Key())
	var m rigidMotionFrame
	capture := func(history bool) {
		m.reset()
		group.CaptureDataForView(LightsForRender{}, view)
		m.capture(&group, state, history)
	}
	b.jointTransforms[255][12] = 1
	capture(false)
	if len(m.skin.draws) != 0 || len(m.pending) != 0 {
		t.Fatal("first frame should only seed joint history")
	}
	m.submitted()
	b.ModelPtr()[12] = 50
	capture(true)
	if m.hasChanges() {
		t.Fatal("world-space joints already include the model transform")
	}
	m.submitted()

	// A failed frame must not advance history. Repacking after culling
	// changes the visible index, and simulation can run ahead of rendering.
	b.jointTransforms[255][12] = 2
	capture(true)
	a.Deactivate()
	b.jointTransforms[255][12] = 3
	m.reset()
	group.CaptureDataForView(LightsForRender{}, view)
	b.jointTransforms[255][12] = 4
	updates := b.updates
	m.capture(&group, state, true)
	if b.updates != updates || !m.hasChanges() || len(m.skin.draws) != 1 {
		t.Fatal("missing bone motion or read live pose")
	}
	draw := m.skin.draws[0]
	if draw.mesh != group.Mesh || draw.fresh || draw.previous[255][12] != 1 || draw.current[255][12] != 3 {
		t.Fatal("history used a packed index, live pose or unsubmitted frame")
	}
	m.submitted()
	capture(true)
	if len(m.skin.draws) != 1 || m.skin.draws[0].previous[255][12] != 3 {
		t.Fatal("new capture overwrote last submitted palette")
	}
	m.submitted()
	if n := testing.AllocsPerRun(100, func() {
		b.jointTransforms[255][12]++
		capture(true)
		m.submitted()
	}); n != 0 {
		t.Fatalf("steady-state skinned motion allocated %g times", n)
	}
}

func TestSkinnedMotionRejectsStalePoses(t *testing.T) {
	group := skinnedMotionGroup(t, "basic_skinned", 2)
	inst := group.Instances[0].(*jointTestInstance)
	view := newRenderViewFrame(newRenderView(RenderViewOptions{TemporalAA: true}, 0))
	state := group.viewStateForView(view.Key())
	var m rigidMotionFrame
	fresh := func() {
		t.Helper()
		group.CaptureDataForView(LightsForRender{}, view)
		m.capture(&group, state, true)
		if !m.hasChanges() || len(m.skin.draws) != 1 || !m.skin.draws[0].fresh ||
			m.skin.draws[0].previous != nil || len(m.skin.draws[0].current) != len(inst.jointTransforms) {
			t.Fatal("missing rejection for new instance or changed binding")
		}
		m.submitted()
	}
	fresh()
	inst.SetSkinPalette(nil)
	fresh()
	inst.SetSkinPalette([]matrix.Mat4{matrix.Mat4Identity()})
	fresh()
	group.Mesh = NewMesh("replacement", testVerts(), []uint32{0, 1, 2})
	fresh()
	state.geometry.culled = true
	m.capture(&group, state, true)
	if !m.hasChanges() || len(m.skin.draws) != 0 {
		t.Fatal("culled rig must invalidate stationary history without drawing")
	}
	m.submitted()
	state.geometry.culled = false
	fresh()
}

func TestSkinnedMotionRejectsInvalidGroup(t *testing.T) {
	group := skinnedMotionGroup(t, "basic_skinned", 1, 2)
	view := newRenderViewFrame(newRenderView(RenderViewOptions{}, 0))
	group.CaptureDataForView(LightsForRender{}, view)
	state := group.viewStateForView(view.Key())
	check := func() {
		t.Helper()
		var m rigidMotionFrame
		m.capture(&group, state, true)
		if m.hasChanges() {
			t.Fatal("invalid joint capture produced motion")
		}
	}
	palette := state.frameData.bound[jointBinding]
	state.frameData.bound[jointBinding] = palette[:len(palette)-1]
	check()
	state.frameData.bound[jointBinding] = palette
	binary.NativeEndian.PutUint32(palette[jointHeaderSize:], 2) // points into the first instance
	check()
	state.frameData.bound = nil
	check()
}

func TestSkinnedMotionSeparateViewsAndHistoryReset(t *testing.T) {
	group := skinnedMotionGroup(t, "basic_skinned", 1)
	inst := group.Instances[0].(*jointTestInstance)
	var histories [2]rigidMotionFrame
	var views [2]RenderViewFrame
	for i := range views {
		views[i] = newRenderViewFrame(newRenderView(RenderViewOptions{TemporalAA: true}, uint64(i)))
	}
	capture := func(i int, x matrix.Float, history bool) {
		inst.jointTransforms[0][12] = x
		group.CaptureDataForView(LightsForRender{}, views[i])
		histories[i].capture(&group, group.viewStateForView(views[i].Key()), history)
	}
	for i := range views {
		capture(i, 1, false)
		histories[i].submitted()
	}
	capture(0, 10, false) // camera cut in just one pane
	if len(histories[0].skin.draws) != 0 {
		t.Fatal("camera cut reused previous skin motion")
	}
	histories[0].submitted()
	for i, want := range []matrix.Float{10, 1} {
		capture(i, 11, true)
		draws := histories[i].skin.draws
		if len(draws) != 1 || draws[0].fresh || draws[0].previous[0][12] != want {
			t.Fatalf("view %d lost its own submitted pose", i)
		}
	}
}
