package content_previews

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

type stagePreviewEditor struct {
	previewTestEditor
	files *pfs.FileSystem
}

func (e stagePreviewEditor) ProjectFileSystem() *pfs.FileSystem { return e.files }

func TestStagePreviewCache(t *testing.T) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	fs, err := pfs.New(t.TempDir())
	must(err)
	defer fs.Close()
	cache := db.New()
	ed := stagePreviewEditor{previewTestEditor{&cache}, &fs}
	add := func(id, kind, data string) db.CachedContent {
		cc := db.CachedContent{Path: id, Config: db.ContentConfig{Type: kind, ID: id}}
		must(fs.WriteFile(id, []byte(data), 0644))
		cache.IndexCachedContent(cc)
		return cc
	}
	model := add("model", db.Mesh{}.TypeName(), "source")
	model.Product = "converted"
	must(fs.WriteFile(model.Product, []byte("product"), 0644))
	cache.IndexCachedContent(model)
	for _, id := range []string{"albedo", "instance", "unrelated"} {
		add(id, db.Texture{}.TypeName(), "pixels")
	}
	add("mat", db.Material{}.TypeName(), `{"Textures":[{"Texture":"albedo"}],"PrepassMaterial":"depth"}`)
	add("depth", db.Material{}.TypeName(), `{}`)
	cc := add("stage", db.Stage{}.TypeName(), fmt.Sprintf(
		`{"Meshes":["cube",%q],"Materials":["basic.material","mat"],"Textures":["instance"]}`,
		kaiju_mesh.MeshRefString("model", "roof")))
	p := ContentPreviewer{ed: ed}
	cfg := lighting.Default()
	key := func(c lighting.Config) string {
		v, err := lightingKey(c, cc.Id())
		must(err)
		return v
	}
	inputs, err := p.stageInputs(cc, cfg.Default, key(cfg))
	must(err)
	raw, err := json.Marshal(inputs)
	must(err)
	path := stageInputsPath(p.previewPath(cc.Id()))
	must(fs.MkdirAll(filepath.Dir(path), 0755))
	must(fs.WriteFile(path, raw, 0644))
	must(p.writePreviewFile(cc.Id(), previewPNG(t)))

	// Reopen with only the on-disk cache. A hit must restore live save
	// subscriptions without starting a rendering process.
	reopened := ContentPreviewer{ed: ed, inProc: true}
	if !reopened.useCachedStagePreview(cc.Id(), key(cfg)) {
		t.Fatal("expected cached Stage")
	}
	want := []string{"albedo", "depth", "instance", "mat", "model", "stage"}
	if got := reopened.sourceInputs[cc.Id()]; !slices.Equal(got, want) {
		t.Fatalf("tracked assets %v, want %v", got, want)
	}
	reopened.contentSaved("unrelated")
	if len(reopened.pending) != 0 {
		t.Fatal("unrelated texture queued a preview")
	}
	reopened.contentSaved("model")
	reopened.contentSaved("instance")
	reopened.contentSaved("stage")
	reopened.LightingSaved()
	if !slices.Equal(reopened.pending, []string{"stage"}) {
		t.Fatalf("duplicate preview work %v", reopened.pending)
	}
	profile := cfg.Default
	profile.Post.Exposure = .2
	if !p.stageInputsCurrent(inputs, cc.Id(), key(cfg.With("other", "", profile, false))) ||
		p.stageInputsCurrent(inputs, cc.Id(), key(cfg.With(cc.Id(), "", profile, false))) {
		t.Fatal("expected only effective lighting changes to invalidate the thumbnail")
	}
	for _, path := range append(want, model.Product) {
		inputs, err := p.stageInputs(cc, cfg.Default, key(cfg))
		must(err)
		data, err := fs.ReadFile(path)
		must(err)
		must(fs.WriteFile(path, append(data, ' '), 0644))
		if p.stageInputsCurrent(inputs, cc.Id(), key(cfg)) {
			t.Fatalf("stale preview after changing %s", path)
		}
	}
}
