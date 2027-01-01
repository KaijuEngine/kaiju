package content_workspace

import (
	"strings"
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
)

func TestModelReviewText(t *testing.T) {
	plan := &db.ProjectImport{Source: "Imports/Crew.glb", Path: "Content/Crew.glb"}
	diff := db.ModelDiff{SourceChanged: true, Removed: []string{"watch"}, Moved: []string{"scout"}}
	names := []string{"G1", "G2", "G3"}
	summary := modelReviewText(nil, plan, diff, names)
	for _, want := range []string{plan.Source, plan.Path, "3 current Stage instances", "G1, G2, G3", "watch", "scout", "map their new keys"} {
		if !strings.Contains(summary, want) {
			t.Errorf("missing %q in %q", want, summary)
		}
	}
	diff.Removed = nil
	if !strings.Contains(modelReviewText(nil, plan, diff, names), "outside Stage undo") {
		t.Fatal("missing replacement warning")
	}
}
