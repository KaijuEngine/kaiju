package authoring

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestSpriteRendererStageBoundsAndPersistence(t *testing.T) {
	d, s := spriteFixture(t)
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	doc := s.Document()
	d.Name = "Sprite"
	group := call(t, d, "stage.create", args{"name": "Parent", "position": []any{5, 1, 0}, "scale": []any{2, 1, 1}}).(args)
	fields := args{"Sprite": doc.ContentID, "Region": doc.Regions[0].ID, "Size": []any{4, 2}, "Opacity": .5, "Order": -1, "FlipX": true}
	child := call(t, d, "stage.create", args{"kind": "sprite", "name": "Face", "parent": group["id"], "fields": fields}).(args)
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	reopened := open(t, d.Files.Root.Name(), d.Name)
	b := reopened.Stage.Entities[0].Children[0].DataBinding[0]
	settings, err := reopened.SpriteSettings(b)
	if err != nil || settings.Region != fields["Region"] || !settings.FlipX || settings.Order != -1 || settings.Opacity != .5 || settings.Tint != matrix.ColorWhite() {
		t.Fatal(settings, err)
	}
	for _, id := range []any{group["id"], child["id"]} {
		bounds, err := reopened.StageBounds(args{"id": id})
		if err != nil || bounds["size"] != (matrix.Vec3{8, 2, 0}) || bounds["center"] != (matrix.Vec3{5, 1, 0}) {
			t.Fatal(bounds, err)
		}
	}
	fields["Region"] = "deleted"
	if _, err := reopened.Call("stage.create", args{"kind": "sprite", "fields": fields}); err == nil {
		t.Fatal("accepted stale region ID")
	}
}
