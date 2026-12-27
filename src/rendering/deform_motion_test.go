package rendering

import (
	"encoding/binary"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
)

func TestDeformMotionUsesSubmittedVertices(t *testing.T) {
	group := rigidGroup()
	a, b := newTestDrawInstance(), newTestDrawInstance()
	group.AddInstance(a)
	group.AddInstance(b)
	view := newRenderViewFrame(newRenderView(RenderViewOptions{TemporalAA: true}, 0))
	mesh := group.Mesh
	verts := testVerts()
	mesh.MeshId.vertexCount = uint32(len(verts))
	var frame rigidMotionFrame
	capture := func() {
		group.CaptureDataForView(LightsForRender{}, view)
		frame.capture(&group, group.viewStateForView(view.Key()), true)
	}
	capture()
	frame.submitted()
	if !mesh.trackDeformation || mesh.deformPositions != nil || frame.deform.previous.meshes != nil {
		t.Fatal("ordinary mesh should watch for uploads without storing positions")
	}
	verts[0].Position[0] = 1
	mesh.captureVertexUpdate(verts)
	capture()
	if len(frame.draws) != 2 || !frame.draws[0].fresh || !frame.draws[1].fresh {
		t.Fatal("first deformation needs fresh samples")
	}
	frame.submitted()
	verts[0].Position[0] = 2
	mesh.captureVertexUpdate(verts)
	capture()
	frame.reset() // Recording failed.
	verts[0].Position[0] = 3
	mesh.captureVertexUpdate(verts)
	b.ModelPtr()[12] = 4
	capture()
	draws := frame.skin.draws
	if len(frame.draws) != 0 || len(draws) != 2 || !draws[0].unskinned ||
		draws[0].positionOffset != 1 || draws[1].positionOffset != 1 ||
		draws[1].previous[0][12] != 0 || draws[1].current[0][12] != 4 ||
		frame.deform.count != len(verts) || frame.deform.upload[0][0][0] != 1 {
		t.Fatal("expected one shared submitted pose and independent model motion")
	}
	frame.submitted()
	mesh.captureVertexUpdate(verts)
	capture()
	if frame.hasChanges() || frame.deform.count != 0 {
		t.Fatal("unchanged positions should skip motion, even on repeated uploads")
	}
	frame.submitted()
	if n := testing.AllocsPerRun(100, func() {
		verts[0].Position[0]++
		mesh.captureVertexUpdate(verts)
		capture()
		frame.submitted()
	}); n != 0 {
		t.Fatalf("steady-state deformation allocated %g times", n)
	}
	mesh.resetVertexHistory(nil)
	capture()
	if len(frame.draws) != 2 || !frame.draws[0].fresh || len(frame.skin.draws) != 0 {
		t.Fatal("replacement topology inherited deformation")
	}
}

func TestDeformMotionSkinnedViews(t *testing.T) {
	group := skinnedMotionGroup(t, "pbr_skinned", 1)
	inst := group.Instances[0].(*jointTestInstance)
	mesh := group.Mesh
	mesh.dynamic = true
	mesh.MeshId.vertexCount = 3
	mesh.deformPositions = make([]matrix.Vec3, 3)
	var frames [2]rigidMotionFrame
	var views [2]RenderViewFrame
	capture := func(i int, x matrix.Float, history bool) {
		mesh.deformPositions[2][0] = x
		inst.jointTransforms[0][12] = x * 2
		group.CaptureDataForView(LightsForRender{}, views[i])
		frames[i].capture(&group, group.viewStateForView(views[i].Key()), history)
	}
	for i := range views {
		views[i] = newRenderViewFrame(newRenderView(RenderViewOptions{TemporalAA: true}, uint64(i)))
		capture(i, 1, false)
		frames[i].submitted()
	}
	capture(0, 5, false)
	if frames[0].deform.count != 0 || len(frames[0].skin.draws) != 0 {
		t.Fatal("camera cut reused previous positions")
	}
	frames[0].submitted()
	for i, prev := range []matrix.Float{5, 1} {
		capture(i, 7, true)
		m := &frames[i]
		if len(m.skin.draws) != 1 || m.skin.draws[0].unskinned || m.skin.draws[0].positionOffset != 1 ||
			m.skin.draws[0].previous[0][12] != prev*2 || m.deform.upload[0][2][0] != prev {
			t.Fatalf("view %d lost its previous local positions or skinning", i)
		}
		m.submitted()
		mesh.deformPositions[1][0]++
		capture(i, 7, true)
		if len(m.skin.draws) != 1 || m.skin.draws[0].positionOffset == 0 {
			t.Fatal("stationary joints hid vertex motion")
		}
	}
}

func TestDeformMotionUpload(t *testing.T) {
	var d deformMotionFrame
	meshes := []*Mesh{{deformPositions: []matrix.Vec3{{1, 2, 3}, {4}}}, {deformPositions: []matrix.Vec3{{5}}}}
	for _, m := range meshes {
		d.capture(m, false)
		m.deformPositions[0][0]++
	}
	d.previous, d.pending = d.pending, d.previous
	draws := make([]skinnedMotionDraw, len(meshes))
	for i, m := range meshes {
		s := d.capture(m, true)
		if d.capture(m, true).offset != s.offset {
			t.Fatal("second material needs the same vertex stream")
		}
		draws[i] = skinnedMotionDraw{current: []matrix.Mat4{{}}, previous: []matrix.Mat4{{}}, positionOffset: s.offset, unskinned: true}
	}
	const base = 2*jointHeaderSize + 6*mat4Size
	const size = base + 3*jointHeaderSize
	if skinnedMotionSize(draws, d.count, uint32(size)) != size || skinnedMotionSize(draws, d.count, uint32(size-1)) != 0 {
		t.Fatal("incorrect vertex upload size or storage range limit")
	}
	dst := make([]byte, size)
	packSkinnedMotion(dst, draws, matrix.Mat4Identity(), &d)
	for i, start := range []uint32{uint32(base / 16), uint32(base/16 + 2)} {
		h := dst[i*jointHeaderSize:]
		if binary.NativeEndian.Uint32(h[4:]) != ^uint32(0) || binary.NativeEndian.Uint32(h[12:]) != start {
			t.Fatalf("incorrect model flag or position offset for draw %d", i)
		}
	}
	for i, want := range [][4]float32{{1, 2, 3, 1}, {4, 0, 0, 1}, {5, 0, 0, 1}} {
		if *(*[4]float32)(unsafe.Pointer(&dst[base+i*16])) != want {
			t.Fatalf("incorrect homogeneous position %d", i)
		}
	}
}
