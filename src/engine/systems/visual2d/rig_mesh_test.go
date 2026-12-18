package visual2d

import (
	"bytes"
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func rigSheet(t *testing.T) SpriteDocument {
	t.Helper()
	d, err := DecodeSprite([]byte(spriteFixture), "sheet")
	if err != nil {
		t.Fatal(err)
	}
	mesh, err := NewRigGrid("face", "", "idle", matrix.Vec2{32, 16}, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	d.Rig = &Rig{Meshes: []RigMesh{mesh}, Bones: []RigBone{
		{ID: "lower", Parent: "upper", Pivot: matrix.Vec2{8, 0}, End: matrix.Vec2{16, 0}},
		{ID: "upper", End: matrix.Vec2{8, 0}},
	}, Attachments: []RigAttachment{{ID: "tip", Bone: "lower", Position: matrix.Vec2{16, 0}}}}
	return d
}

func TestRigManualGeometry(t *testing.T) {
	d := rigSheet(t)
	m := &d.Rig.Meshes[0]
	if m.Vertices[5] != (matrix.Vec2{32, 16}) || m.Vertices[1] != (matrix.Vec2{16, 0}) || len(m.Triangles) != 12 {
		t.Fatal(m)
	}
	for _, dims := range [][2]int{{-1, 1}, {1, 0}, {1000000000, 1000000000}, {256, 256}} {
		if _, err := NewRigGrid("x", "", "idle", matrix.Vec2{32, 16}, dims[0], dims[1]); err == nil {
			t.Fatal("grid", dims)
		}
	}
	manual := []uint32{0, 1, 4, 0, 4, 3, 1, 2, 5, 1, 5, 4}
	if err := m.SetTriangles(manual); err != nil {
		t.Fatal(err)
	}
	manual[0] = 1
	if m.Triangles[0] != 0 {
		t.Fatal("aliased caller")
	}
	if err := m.SetVertex(4, matrix.Vec2{18, 14}); err != nil {
		t.Fatal(err)
	}
	before := d.Clone()
	if err := m.SetVertex(4, m.Vertices[0]); err == nil {
		t.Fatal("zero area")
	}
	for _, triangles := range [][]uint32{{0, 1}, {1, 1, 2}, {0, 1, 2}, {0, 3, 4, 3, 0, 4}, {0, 3, ^uint32(0)}} {
		if err := m.SetTriangles(triangles); err == nil {
			t.Fatal("triangles", triangles)
		}
	}
	if !reflect.DeepEqual(before, d) {
		t.Fatal("rejected edits changed mesh")
	}
}

func TestRigAutomaticAndPaintedWeights(t *testing.T) {
	d := rigSheet(t)
	m := &d.Rig.Meshes[0]
	if err := m.AutoWeight(d.Rig.Bones); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.Weights[0], []BoneWeight{{"upper", 1}}) || !slices.Equal(m.Weights[1], []BoneWeight{{"lower", 1}}) {
		t.Fatal(m.Weights)
	}
	other := d.Clone()
	slices.Reverse(other.Rig.Bones)
	if err := other.Rig.Meshes[0].AutoWeight(other.Rig.Bones); err != nil || !reflect.DeepEqual(other.Rig.Meshes[0].Weights, m.Weights) {
		t.Fatal("bone order affected weighting", err)
	}
	if err := m.Paint(1, "upper", .25); err != nil || !slices.Equal(m.Weights[1], []BoneWeight{{"lower", .75}, {"upper", .25}}) {
		t.Fatal(m.Weights[1], err)
	}
	if err := m.Paint(1, "lower", 0); err != nil || !slices.Equal(m.Weights[1], []BoneWeight{{"upper", 1}}) {
		t.Fatal(m.Weights[1], err)
	}
	if err := m.Paint(1, "upper", 0); err != nil || len(m.Weights[1]) != 0 {
		t.Fatal(m.Weights[1], err)
	}
	m.Weights[2] = []BoneWeight{{"upper", 1}, {"lower", 2}, {"upper", 1}}
	if err := m.Normalize(); err != nil || !slices.Equal(m.Weights[2], []BoneWeight{{"upper", .5}, {"lower", .5}}) {
		t.Fatal(m.Weights[2], err)
	}
	if err := d.Rig.Validate(d); err != nil {
		t.Fatal(err)
	}
	if err := m.Paint(2, "upper", matrix.NaN()); err == nil {
		t.Fatal("NaN paint")
	}
	m.Weights[0][0].Weight = 3
	m.Weights[3] = []BoneWeight{{"upper", -1}}
	if err := m.Normalize(); err == nil || m.Weights[0][0].Weight != 3 {
		t.Fatal("bad stroke changed other weights")
	}
}

func TestRigBindingsFollowReimport(t *testing.T) {
	d := rigSheet(t)
	d.Layers = []SpriteLayer{
		{ID: "eyes", Name: "Eyes", Region: "idle", Pivot: matrix.Vec2{4, 6}, Offset: matrix.Vec2{9, 8}, Visible: true, Opacity: 1, Tint: matrix.ColorWhite()},
		{ID: "back", Name: "Back", Texture: "alternate", Opacity: 1, Tint: matrix.ColorWhite()},
	}
	layer, err := NewRigGrid("detail", "eyes", "", matrix.Vec2{32, 16}, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	d.Rig.Meshes = append(d.Rig.Meshes, layer)
	d.Rig.SyncOrigins(d)
	if d.Rig.Meshes[1].Origin != (matrix.Vec2{13, 6}) {
		t.Fatal(d.Rig.Meshes[1])
	}
	if err := d.Rig.Meshes[1].Paint(0, "upper", 1); err != nil {
		t.Fatal(err)
	}
	d.Rig.Poses = []RigPose{{ID: "tilt", Bones: []BoneDelta{{Bone: "upper", Rotation: 90}}}}
	// Rename, reorder, relocate in the atlas and adjust layer placement.
	d.Layers[0].Name = "Eyelids"
	d.Layers[0].Offset[0] += 2
	slices.Reverse(d.Layers)
	d.Regions[0].Name = "Relaxed"
	d.Regions[0].Source[0] += 5
	d.Rig.SyncOrigins(d)
	raw, err := d.RuntimeBytes(matrix.Vec2i{128, 64})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := DecodeSprite(raw, d.ContentID)
	if err != nil {
		t.Fatal(err)
	}
	m, ok := saved.Rig.MeshFor("eyes", "idle")
	if !ok || m.ID != "detail" || m.Origin != (matrix.Vec2{15, 6}) {
		t.Fatal(m)
	}
	if fallback, ok := saved.Rig.MeshFor("other", "idle"); !ok || fallback.ID != "face" {
		t.Fatal(fallback)
	}
	sample, err := saved.Rig.Sample(RigOptions{Pose: "tilt"})
	if err != nil || sample.Meshes["detail"][0].Distance(matrix.Vec2{-21, 9}) > .001 {
		t.Fatal(sample, err)
	}
	if again, err := saved.RuntimeBytes(matrix.Vec2i{128, 64}); err != nil || !bytes.Equal(again, raw) {
		t.Fatal(err)
	}
	saved.Regions[0].Source[2]--
	if err := saved.Rig.Validate(saved); err == nil {
		t.Fatal("accepted resized source clipping a mesh")
	}
	d.Layers = d.Layers[:1]
	if err := d.Rig.Validate(d); err == nil {
		t.Fatal("accepted removed layer")
	}
}
