package project

import (
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
)

func TestTerrainContentStaysEditorOnly(t *testing.T) {
	p := guidProject(t)
	guidAsset(t, p, "Terrain", "terrain-src", `{"material":"terrain-material"}`, "")
	guidAsset(t, p, "Texture", "published", "runtime", "")
	if err := db.EditFolderDefaults(p.FileSystem(), "Content/Fixtures", func(d *db.FolderDefaults) { d.AlwaysPackage = true }); err != nil {
		t.Fatal(err)
	}
	p.Settings.KeepAssets = "*"
	items, err := p.packageContent()
	if err != nil || len(items) != 1 || items[0].Id() != "published" {
		t.Fatal(items, err)
	}
}
