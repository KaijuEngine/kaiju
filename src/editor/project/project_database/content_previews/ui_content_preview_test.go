package content_previews

import (
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/automation"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

func TestUIThumbnailInputs(t *testing.T) {
	files, err := pfs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	cache := db.New()
	project := &authoring.Document{Files: &files, Cache: &cache}
	const source = `<kui version="1"><prop name="station" type="string" default="North"/>
	<prop name="platform" type="integer"/><body key="root">{station} {platform}</body></kui>`
	item, err := db.CreateDocumentAt(&files, &cache, "Content/Station.kui", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	if !HasSourcePreview(item) {
		t.Fatal("saved screen has no preview")
	}
	screen, err := authoring.OpenStudio(project, item.Id())
	if err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		data, err := automation.StudioSampleData(project, screen)
		if err != nil {
			t.Fatal(err)
		}
		result, err := screen.Compile(project, data)
		if err != nil || !strings.Contains(result.HTML, want) {
			t.Fatalf("expected %q in thumbnail markup, got %v, %v", want, result, err)
		}
	}
	check("North 0")
	suite := automation.StudioSuite{Scenarios: []automation.StudioScenario{{
		Name: "Arrival", View: automation.StudioView{Width: 1280, Height: 720, DPR: 1},
		Data: automation.Args{"platform": 9, "station": "Override"},
	}}}
	if _, err := automation.SaveStudioSuite(&files, item.Id(), suite); err != nil {
		t.Fatal(err)
	}
	check("North 9")
	item.Missing = true
	if HasSourcePreview(item) {
		t.Fatal("missing screen requested a thumbnail")
	}
}

func TestUIThumbnailDependencySave(t *testing.T) {
	cache := db.New()
	p := ContentPreviewer{
		ed: previewTestEditor{cache: &cache}, inProc: true,
		sourceInputs: map[string][]string{"screen": {"style", "card", "screen"}, "other": {"logo", "other"}},
	}
	p.contentSaved("style")
	if !slices.Equal(p.pending, []string{"screen"}) {
		t.Fatalf("unexpected previews queued after a stylesheet save: %v", p.pending)
	}
}
