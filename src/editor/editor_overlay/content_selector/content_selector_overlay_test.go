package content_selector

import (
	"testing"

	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_database/content_previews"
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
	cache content_database.Cache
}

func (e *pickerEditor) Host() *engine.Host                                   { return e.host }
func (e *pickerEditor) Cache() *content_database.Cache                       { return &e.cache }
func (e *pickerEditor) ContentPreviewer() *content_previews.ContentPreviewer { return nil }

func TestMaterialPickerRetainsClearOption(t *testing.T) {
	data, _ := selectorOptions(&pickerEditor{}, "Material")
	if data.WideTiles || len(data.Options) != 1 || data.Options[0].Name != "None" || data.Options[0].Id != "" {
		t.Fatalf("unexpected material picker defaults: %+v", data)
	}
}

func TestTerrainPicker(t *testing.T) {
	db, err := assets.NewFileDatabase("../../editor_embedded_content/editor_content")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	host := engine.NewHost("Picker", nil, db)
	host.Window = windowing.NewHeadless(1280, 720)
	*host.TextureCache() = rendering.NewTextureCache(nil, db)
	ed := &pickerEditor{host: host, cache: content_database.New()}
	var selected string
	cancelled := 0
	open := func() *ContentSelector {
		t.Helper()
		picker, err := Show(ed, "Terrain", func(id string) { selected = id }, func() { cancelled++ })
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

	add := func(id, name, path, kind string, missing bool) {
		ed.cache.IndexCachedContent(content_database.CachedContent{
			Path: path, Missing: missing, Config: content_database.ContentConfig{ID: id, Name: name, Type: kind},
		})
	}
	add("weather", "Wind & Rain", "Content/Wind & Rain.terrain", "Terrain", false)
	add("west", "Meadow", "Content/West/Meadow.terrain", "Terrain", false)
	add("east", "Meadow", "Content/East/Meadow.terrain", "Terrain", false)
	add("rvt", "Meadow", "Content/Meadow.rvt", "RVT", false)
	add("missing", "Missing", "Content/Deleted.terrain", "Terrain", true)
	p = open()
	items := p.list.Children
	if !p.list.HasClass("wideTiles") || len(items) != 3 || items[0].Attribute("data-folder") != "Content/East" || items[1].Attribute("data-folder") != "Content/West" || items[2].Attribute("title") != "Wind & Rain" {
		t.Fatal("expected present terrains sorted by display name and folder")
	}
	if _, ok := p.doc.GetElementById("preview-weather"); !ok {
		t.Fatal("missing thumbnail for terrain")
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
	filter("West")
	if items[0].UI.IsActive() || !items[1].UI.IsActive() || items[2].UI.IsActive() {
		t.Fatal("folder search did not disambiguate Meadow")
	}
	filter(" RAIN ")
	if !empty.HasClass("hidden") || items[0].UI.IsActive() || items[1].UI.IsActive() || !items[2].UI.IsActive() {
		t.Fatal("search did not narrow results to Wind & Rain")
	}
	items[2].UI.ExecuteEvent(ui.EventTypeClick)
	if selected != "weather" || cancelled != 1 {
		t.Fatalf("picked %q, cancellations %d", selected, cancelled)
	}
}
