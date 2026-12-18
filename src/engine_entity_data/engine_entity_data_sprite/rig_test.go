package engine_entity_data_sprite

import (
	"testing"

	"kaijuengine.com/engine"
	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	"kaijuengine.com/matrix"
)

func rigFixture() v.SpriteDocument {
	d := partsFixture()
	row := []v.BoneWeight{{Bone: "root", Weight: 1}}
	clip := func(id string, delta matrix.Vec2) v.RigClip {
		return v.RigClip{ID: id, Duration: 1, Bones: []v.BoneTrack{{Bone: "root", Keys: []v.BoneKey{{}, {Time: 1, Offset: delta}}}}}
	}
	d.Rig = &v.Rig{
		Meshes:      []v.RigMesh{{ID: "face", Region: "panel", Vertices: []matrix.Vec2{{0, 0}, {8, 0}, {8, 6}, {0, 6}}, Triangles: []uint32{0, 1, 3}, Weights: [][]v.BoneWeight{row, row, nil, row}}},
		Bones:       []v.RigBone{{ID: "root", End: matrix.Vec2{8, 0}}},
		Attachments: []v.RigAttachment{{ID: "pin", Bone: "root", Position: matrix.Vec2{4, 3}}},
		Clips:       []v.RigClip{clip("right", matrix.Vec2{4, 2}), clip("left", matrix.Vec2{-4, -2})},
		Poses:       []v.RigPose{{ID: "up", Vertices: []v.VertexDelta{{Mesh: "face", Vertex: 0, Offset: matrix.Vec2{0, -2}}}}},
		Parameters:  []v.RigParameter{{ID: "lift", Pose: "up"}},
	}
	return d
}

func rigAtlas(_ string) (matrix.Vec2i, error) { return matrix.Vec2i{16, 16}, nil }

func TestSpriteRigTrimMirroringAndPicking(t *testing.T) {
	doc := rigFixture()
	for i := range 4 {
		d := SpriteRendererEntityData{Sprite: "sheet", RigClip: "left", RigTime: .5, Size: matrix.Vec2{24, 10}, FlipX: i&1 != 0, FlipY: i&2 != 0}
		parts, err := d.Parts(doc, rigAtlas)
		if err != nil {
			t.Fatal(err)
		}
		part := &parts[0]
		verts, ids := sprite.Geometry(parts)
		if len(verts) != 3 || len(ids) != 3 || part.MeshID() != "face" {
			t.Fatalf("unexpected mesh %d %v", len(verts), ids)
		}
		a, b, c := verts[ids[0]].Position, verts[ids[1]].Position, verts[ids[2]].Position
		if b.Subtract(a).Cross(c.Subtract(a))[2] <= 0 {
			t.Fatal("reflected winding")
		}
		center, inside, outside := matrix.Vec2{-4, 1}, matrix.Vec2{-8, 2.5}, matrix.Vec2{1, -1}
		for axis, flip := range [2]bool{d.FlipX, d.FlipY} {
			if flip {
				center[axis] *= -1
				inside[axis] *= -1
				outside[axis] *= -1
			}
		}
		if part.Quad.Center != center || part.Quad.Size != (matrix.Vec2{16, 6}) {
			t.Fatalf("unreferenced point expanded bounds %v", part.Quad)
		}
		if uv, ok := part.Sample(inside); !ok || uv.Scale(16) != (matrix.Vec2{6, 4.5}) {
			t.Fatal(uv, ok)
		}
		if _, hit := part.Sample(outside); hit {
			t.Fatal("picked hole in triangle")
		}
		sample, err := d.RigSample(doc)
		if err != nil {
			t.Fatal(err)
		}
		e := engine.NewEntity(nil)
		e.Transform.SetPosition(matrix.Vec3{11, 5, 2})
		p := Playback{document: doc, entity: e, applied: d, settings: d, rig: &rigPlayback{sample: sample}, poses: map[string]spritePose{"": {parts: parts}}}
		pin, ok := p.Attachment("pin")
		box, valid := p.Bounds()
		if !ok || !valid || pin != box.Center || pin != (matrix.Vec3{11 + center[0], 5 + center[1], 2}) {
			t.Fatal(pin, ok, box, valid)
		}
	}
}

func TestSpriteRigMixedAnimationAndLayers(t *testing.T) {
	doc := rigFixture()
	d := SpriteRendererEntityData{Sprite: "sheet", RigClip: "right", RigTime: 1, RigBlendClip: "left", RigBlend: .25, RigAdditiveClip: "right", RigAdditive: .5, RigPose: "up", RigParameters: `{"lift":0.5}`}
	parts, err := d.Parts(doc, rigAtlas)
	if err != nil {
		t.Fatal(err)
	}
	verts, _ := sprite.Geometry(parts)
	if verts[0].Position != (matrix.Vec3{0, 4, 0}) {
		t.Fatal(verts[0].Position)
	}
	doc.Layers = []v.SpriteLayer{
		{ID: "base", Name: "Base", Region: "panel", Visible: true, Tint: matrix.ColorWhite(), Opacity: 1},
		{ID: "top", Name: "Top", Texture: "external", Visible: true, Tint: matrix.ColorWhite(), Opacity: .75, Offset: matrix.Vec2{2, 3}, Pivot: matrix.Vec2{1, 1}, Order: 1},
	}
	doc.Rig.Meshes[0].Region = ""
	doc.Rig.Meshes[0].Layer = "top"
	doc.Rig.SyncOrigins(doc)
	d.Tint, d.Opacity = matrix.ColorWhite(), .5
	parts, err = d.Parts(doc, rigAtlas)
	if err != nil {
		t.Fatal(err)
	}
	verts, ids := sprite.Geometry(parts)
	if len(parts) != 2 || parts[0].MeshID() != "" || parts[1].MeshID() != "face" || len(verts) != 7 || len(ids) != 9 || verts[4].Position != (matrix.Vec3{-1, 4, 0}) || verts[4].Color[3] != .375 {
		t.Fatalf("wrong layered pose %v %v", parts, verts)
	}
	d.Layer = "base"
	parts, err = d.Parts(doc, rigAtlas)
	if err != nil || len(parts) != 1 || parts[0].MeshID() != "" {
		t.Fatal("unrigged solo", parts, err)
	}
	d.Layer = "top"
	if _, err = d.Parts(doc, func(id string) (matrix.Vec2i, error) {
		if id == "external" {
			return matrix.Vec2i{2, 2}, nil
		}
		return rigAtlas(id)
	}); err == nil {
		t.Fatal("accepted undersized external image")
	}
}

func TestSpriteRigBindingValidation(t *testing.T) {
	doc := rigFixture()
	for _, d := range []SpriteRendererEntityData{
		{RigClip: "missing"}, {RigPose: "missing"}, {RigBlendClip: "missing"}, {RigAdditiveClip: "missing"},
		{RigBlend: 1.1}, {RigAdditive: -1}, {RigSpeed: -1}, {RigTime: -1},
		{RigParameters: "null"}, {RigParameters: "[]"}, {RigParameters: `{"lift":null}`}, {RigParameters: `{"unknown":1}`},
		{Clip: "walk", RigPose: "up"}, {RepeatX: true}, {DrawMode: DrawModeNineSlice},
	} {
		if err := d.ValidateRig(doc); err == nil {
			t.Fatalf("accepted %+v", d)
		}
	}
	plain := partsFixture()
	if err := (SpriteRendererEntityData{RigSpeed: 1}).ValidateRig(plain); err != nil {
		t.Fatal(err)
	}
	if err := (SpriteRendererEntityData{RigClip: "right"}).ValidateRig(plain); err == nil {
		t.Fatal("rig settings without a rig")
	}
	doc.Rig.Meshes[0].Region = "stale"
	if err := (SpriteRendererEntityData{}).ValidateRig(doc); err == nil {
		t.Fatal("stale region")
	}
}

func TestSpriteRigAttachmentsUseHiddenCanvas(t *testing.T) {
	doc := rigFixture()
	doc.Layers = []v.SpriteLayer{{ID: "hidden", Name: "Hidden", Region: "panel", Visible: false}}
	d := SpriteRendererEntityData{Sprite: "sheet", OverridePivot: true, Pivot: matrix.Vec2{6, 5}, FlipX: true, DrawMode: DrawModeFit, Size: matrix.Vec2{24, 25}}
	parts, err := d.Parts(doc, rigAtlas)
	if err != nil || len(parts) != 0 {
		t.Fatal(err, parts)
	}
	sample, err := d.RigSample(doc)
	if err != nil {
		t.Fatal(err)
	}
	e := engine.NewEntity(nil)
	p := Playback{document: doc, entity: e, applied: d, settings: d, rig: &rigPlayback{sample: sample}, poses: map[string]spritePose{"": {parts: parts}}}
	if _, ok := p.Bounds(); ok {
		t.Fatal("hidden layers reported visible geometry")
	}
	if pt, ok := p.Attachment("pin"); !ok || pt != (matrix.Vec3{4, 4, 0}) {
		t.Fatal(pt, ok)
	}
}
