package vfx_workspace

import (
	"testing"

	"kaijuengine.com/editor/authoring/vfxdoc"
	"kaijuengine.com/editor/project"
)

func TestDraftRecipeAssetReferences(t *testing.T) {
	doc, err := vfxdoc.NewDraft([]byte(`{"version":1,"name":"Test","recipes":{
		"flare":{"capacity":1,"rate":1,"lifetime":[1,1],
			"appearance":{"shape":"sprite","texture":"original","color":["#ffffff"],"size":[1]}},
		"unused":{"capacity":1,"rate":1,"lifetime":[1,1],
			"appearance":{"shape":"mesh","mesh":"gem#mesh=Facet","color":["#ffffff"],"size":[1]}}
	},"layers":[{"name":"Instance","recipe":"flare","appearance":{"texture":"override"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	w := Workspace{model: doc}
	for _, id := range []string{"original", "override", "gem"} {
		if err := w.CheckContentGuidChange(project.ContentGuidChange{From: id}); err == nil {
			t.Errorf("draft reference to %q did not block ID change", id)
		}
	}
	for _, id := range []string{"flare", "Facet", "Instance"} {
		if err := w.CheckContentGuidChange(project.ContentGuidChange{From: id}); err != nil {
			t.Errorf("blocked unrelated ID %q: %v", id, err)
		}
	}
}
