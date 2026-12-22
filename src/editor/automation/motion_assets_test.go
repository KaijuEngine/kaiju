package automation

import (
	"os"
	"path/filepath"
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/motion"
)

func TestMotionStockMedia(t *testing.T) {
	old := pfs.EngineFS
	t.Cleanup(func() { pfs.EngineFS = old })
	pfs.EngineFS.EngineFileSystemInterface = os.DirFS("../..").(pfs.EngineFileSystemInterface)
	assets, valid := motionAssets(nil)
	if !valid("kaiju-icon.png") || valid("OpenSans-Regular.bin") {
		t.Fatal("invalid stock image permissions")
	}
	c := motion.New(320, 100)
	c.SetAssets(assets)
	c.Image("kaiju-icon.png", 0, 0, 100, 100)
	c.Text("Motion", 48).Bold().At(210, 50)
	img, err := c.Preview(t.Context(), 320, 100)
	if err != nil {
		t.Fatal(err)
	}
	var icon, text int
	for y := range 100 {
		for x := range 320 {
			if img.RGBAAt(x, y).A < 128 {
				continue
			}
			if x < 100 {
				icon++
			} else {
				text++
			}
		}
	}
	if icon < 500 || text < 500 {
		t.Fatalf("empty stock image or atlas: %d icon pixels, %d text pixels", icon, text)
	}
}

func TestMotionProjectMedia(t *testing.T) {
	root, o := contentProject(t)
	d := o.Current
	name := writeSpriteSheetFixture(t, root)
	sources, err := db.ReadSources(d.Files)
	if err != nil {
		t.Fatal(err)
	}
	d.Cache = sources
	assets, valid := motionAssets(d)
	bad := []string{name, filepath.Join(root, name), "../hero.png", "..\\hero.png", "file:hero.png", "hero.png", "database/project.json", "hero-tex.bin", "unknown"}
	for _, k := range bad {
		if valid(k) || assets.Exists(k) {
			t.Errorf("unexpected media key %q", k)
		}
		if _, err := assets.Read(k); err == nil {
			t.Errorf("unexpected media read %q", k)
		}
		if _, err := assets.ReadText(k); err == nil {
			t.Errorf("unexpected media text read %q", k)
		}
	}
	for _, cc := range []db.CachedContent{
		{Config: db.ContentConfig{ID: "missing", Type: "Texture"}, Path: name, Missing: true},
		{Config: db.ContentConfig{ID: "wrong-type", Type: "Mesh"}, Path: name},
		{Config: db.ContentConfig{ID: "outside", Type: "Texture"}, Path: "database/project.json"},
		{Config: db.ContentConfig{ID: "escape", Type: "Texture"}, Path: "Content/../../image.png"},
	} {
		d.Cache.IndexCachedContent(cc)
		if _, err := assets.Read(cc.Id()); err == nil {
			t.Errorf("accepted invalid texture %q", cc.Id())
		}
	}
	if !valid("hero-tex") {
		t.Fatal("project texture ID unavailable")
	}
	c := motion.New(96, 48)
	c.SetAssets(assets)
	c.Image("hero-tex", 0, 0, 96, 48)
	img, err := c.Preview(t.Context(), 96, 48)
	if err != nil {
		t.Fatal(err)
	}
	if img.RGBAAt(8, 8).R != 255 || img.RGBAAt(0, 0).A != 0 {
		t.Fatal("missing sprite or lost alpha")
	}
	limited := &motionMedia{doc: d, pixelsLeft: 96 * 48}
	if _, err := limited.Read("hero-tex"); err != nil {
		t.Fatal(err)
	}
	if _, err := limited.Read("hero-tex"); err == nil {
		t.Fatal("exceeded capture pixel budget")
	}
	if err := d.Files.WriteFile(name, []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := assets.Read("hero-tex"); err == nil {
		t.Fatal("malformed input accepted")
	}
}
