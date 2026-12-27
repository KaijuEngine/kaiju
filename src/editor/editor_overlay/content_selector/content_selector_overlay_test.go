package content_selector

import (
	"testing"

	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	_ "kaijuengine.com/engine/ui/markup/css/properties"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

type pickerEditor struct {
	editor_workspace.WorkspaceEditorInterface
	host  *engine.Host
	files *pfs.FileSystem
	cache content_database.Cache
}

func (e *pickerEditor) Host() *engine.Host                 { return e.host }
func (e *pickerEditor) ProjectFileSystem() *pfs.FileSystem { return e.files }
func (e *pickerEditor) Cache() *content_database.Cache     { return &e.cache }

func TestMaterialPickerRetainsClearOption(t *testing.T) {
	data, _, err := selectorOptions(&pickerEditor{}, "Material")
	if err != nil {
		t.Fatal(err)
	}
	if data.WideTiles || len(data.Options) != 1 || data.Options[0].Name != "None" || data.Options[0].Id != "" {
		t.Fatalf("unexpected material picker defaults: %+v", data)
	}
}

func TestTerrainPicker(t *testing.T) {
	files, err := pfs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	db, err := assets.NewFileDatabase("../../editor_embedded_content/editor_content")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	host := engine.NewHost("Picker", nil, db)
	host.Window = windowing.NewHeadless(1280, 720)
	*host.TextureCache() = rendering.NewTextureCache(nil, db)
	ed := &pickerEditor{host: host, files: &files}
	var selected string
	cancelled := 0
	open := func() *ContentSelector {
		t.Helper()
		picker, err := Show(ed, "Terrain", func(path string) { selected = path }, func() { cancelled++ })
		if err != nil {
			t.Fatal(err)
		}
		return picker
	}
	p := open()
	empty, _ := p.doc.GetElementById("empty")
	if len(p.list.Children) != 0 || empty.HasClass("hidden") {
		t.Fatal("empty project should show the empty state without a None tile")
	}
	host.Window.Keyboard.SetKeyDownUp(hid.KeyboardKeyEscape)
	if cancelled != 1 || selected != "" {
		t.Fatal("escape must cancel without selecting")
	}

	// Discovery uses filenames. Leave decoding to the workspace on selection.
	if err := files.Root.MkdirAll("database/terrain", 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Wind & Rain.terrain.json", "Meadow.terrain.json", "Meadow.rvt"} {
		if err := files.Root.WriteFile("database/terrain/"+name, nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
	p = open()
	items := p.list.Children
	if !p.list.HasClass("wideTiles") || len(items) != 2 || items[0].Attribute("title") != "Meadow" || items[1].Attribute("title") != "Wind & Rain" {
		t.Fatal("expected both sources by display name in filename order")
	}
	search, _ := p.doc.GetElementById("search")
	empty, _ = p.doc.GetElementById("empty")
	filter := func(q string) {
		search.UI.ToInput().SetTextWithoutEvent(q)
		search.UI.ExecuteEvent(ui.EventTypeChange)
	}
	filter("missing")
	if empty.HasClass("hidden") {
		t.Fatal("no matching terrain should show the empty state")
	}
	filter(" RAIN ")
	if !empty.HasClass("hidden") || items[0].UI.IsActive() || !items[1].UI.IsActive() {
		t.Fatal("search did not narrow results to Wind & Rain")
	}
	items[1].UI.ExecuteEvent(ui.EventTypeClick)
	if selected != "database/terrain/Wind & Rain.terrain.json" || cancelled != 1 {
		t.Fatalf("picked %q, cancellations %d", selected, cancelled)
	}
}
