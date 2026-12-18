package authoring

import (
	"strings"
	"testing"

	"kaijuengine.com/engine/systems/sequence"
	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

func TestSpriteRigSequence(t *testing.T) {
	d, s := spriteFixture(t)
	doc := s.Document()
	mesh, err := v.NewRigGrid("face", "", doc.Regions[0].ID, matrix.Vec2{12, 6}, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	doc.Rig = &v.Rig{Meshes: []v.RigMesh{mesh},
		Clips:      []v.RigClip{{ID: "look", Duration: 1, Vertices: []v.VertexTrack{{Mesh: "face", Vertex: 1, Keys: []v.VertexKey{{}, {Time: 1, Offset: matrix.Vec2{4, 0}}}}}}},
		Poses:      []v.RigPose{{ID: "smile", Vertices: []v.VertexDelta{{Mesh: "face", Vertex: 1, Offset: matrix.Vec2{1, 0}}}}},
		Parameters: []v.RigParameter{{ID: "joy", Pose: "smile"}}}
	if err := s.Edit(doc); err != nil {
		t.Fatal(err)
	}
	if !s.Undo() || s.Document().Rig != nil || !s.Redo() {
		t.Fatal("undo or redo lost rig")
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	d.Name = "Puppet"
	create := func(speed float64) string {
		fields := args{"Sprite": doc.ContentID, "Region": doc.Regions[0].ID, "RigClip": "look", "RigSpeed": speed, "RigParameters": args{"joy": .5}}
		return call(t, d, "stage.create", args{"kind": "sprite", "fields": fields}).(args)["id"].(string)
	}
	actor := create(0)
	running := create(1)
	save := func(id, property string, end any) error {
		var start any = 0.
		if _, ok := end.(string); ok {
			start = ""
		}
		track := sequence.Track{Property: property, Keys: []sequence.Key{{Value: start}, {Time: 1, Value: end}}}
		shot := sequence.Document{Root: "shot", Clips: []sequence.Clip{{ID: "shot", Name: "Shot", Mode: "once", Duration: 1, Speed: 1, Tracks: []sequence.Track{track}}}}
		_, err := d.Animation("animation.save_sequence", args{"id": id, "document": shot})
		return err
	}
	if err := save(running, "sprite.rigTime", 1.); err == nil || !strings.Contains(err.Error(), "RigSpeed") {
		t.Fatal("accepted competing clocks", err)
	}
	for _, p := range []string{"sprite.rigPose", "sprite.rigClip"} {
		if err := save(actor, p, "missing"); err == nil || !strings.Contains(err.Error(), "missing") {
			t.Fatal("stale ID", p, err)
		}
	}
	if err := save(actor, "sprite.rigTime", 1.); err != nil {
		t.Fatal(err)
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	d = open(t, d.Files.Root.Name(), d.Name)
	if err := d.SampleSequence(actor, .5); err != nil {
		t.Fatal(err)
	}
	a, err := d.find(actor)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := d.SpriteSettings(a.get().DataBinding[0])
	if err != nil || settings.RigTime != .5 {
		t.Fatal(settings, err)
	}
	sample, err := settings.RigSample(doc)
	if err != nil || sample.Meshes["face"][1][0] != 14.5 {
		t.Fatal(sample, err)
	}
}
