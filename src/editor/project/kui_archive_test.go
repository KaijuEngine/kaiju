package project

import (
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui/kui"
)

func TestUIStudioArchive(t *testing.T) {
	p := guidProject(t)
	root := p.FileSystem()
	t.Chdir(root.Name())
	for _, dir := range []string{"build", "database/stock", "src"} {
		if err := root.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	guidAsset(t, p, "Stage", "entry", `{"Id":"entry"}`, "")
	p.Settings.EntryPointStage = "entry"
	guidAsset(t, p, "Texture", "badge", "fixture", "")
	guidAsset(t, p, "Css", "palette", `.cost { color: red; background-image: url(badge); }`, "")
	card := guidAsset(t, p, "Kui", "card", `<kui version="1"><style src="palette"></style><body key="root"><span class="cost" key="price">4</span></body></kui>`, "")
	guidAsset(t, p, "Kui", "inventory", `<kui version="1"><body key="root"><use key="row" src="card"/></body></kui>`, "")
	guidAsset(t, p, "Kui", "unused", `<kui version="1"><style src="missing"></style><body key="root"></body></kui>`, "")
	if err := p.cacheDatabase.Expose(root, "inventory", "Inventory"); err != nil {
		t.Fatal(err)
	}
	if err := p.ChangeContentGuid("palette", "theme"); err != nil {
		t.Fatal(err)
	}
	if err := p.PackageDebug(); err != nil {
		t.Fatal(err)
	}
	debug, err := assets.NewDebugContentDatabase()
	if err != nil {
		t.Fatal(err)
	}
	defer debug.Close()
	if err := p.Package(debug); err != nil {
		t.Fatal(err)
	}
	archive, err := assets.NewArchiveDatabase(filepath.Join(root.Name(), "build", "game.dat"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	if !archive.Exists("badge") {
		t.Fatal("omitted CSS texture")
	}
	if archive.Exists("unused") {
		t.Fatal("packaged unused UI")
	}
	for _, reader := range []assets.Database{debug, archive} {
		source, err := reader.ReadText("inventory")
		if err != nil {
			t.Fatal(err)
		}
		res, err := kui.Compile(source, nil, reader.ReadText)
		if err != nil || !strings.Contains(res.HTML, "color: red") || !strings.Contains(res.HTML, ">4</span>") {
			t.Fatal(res, err)
		}
	}
	guidWrite(t, p, card, `<kui version="1"><body key="other"><img key="icon" src="missing-badge" if="inactive"/></body></kui>`)
	if _, err := p.packageContent(); err == nil || !strings.Contains(err.Error(), "missing-badge") {
		t.Fatal("missed hidden texture reference", err)
	}
	guidWrite(t, p, card, `<kui version="1"><style src="unknown"></style><body key="other"/></kui>`)
	if _, err := p.packageContent(); err == nil || !strings.Contains(err.Error(), "unknown") {
		t.Fatal("packaged dangling stylesheet", err)
	}
}
