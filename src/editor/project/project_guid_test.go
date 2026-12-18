package project

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/editor/codegen"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/systems/visual2d"
	sprite "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func TestEffectRecipeReferences(t *testing.T) {
	data := []byte(`{"version":1,"name":"Test","recipes":{
		"flare":{"capacity":1,"rate":1,"lifetime":[1,1],
			"appearance":{"shape":"sprite","texture":"original","color":["#ffffff"],"size":[1],
				"cinematic":{"lighting":"lit","normal":"cloudNormal"}}}
	},"layers":[{"name":"Instance","recipe":"flare","appearance":{"texture":"override"}}]}`)
	for _, id := range []string{"original", "override", "cloudNormal", "flare"} {
		used, err := unsupportedGuidReference("Effect", data, id)
		if err != nil || used != (id != "flare") {
			t.Fatalf("reference %q: %v, %v", id, used, err)
		}
	}
}

func guidProject(t *testing.T) *Project {
	t.Helper()
	p := &Project{cacheDatabase: db.New()}
	var err error
	p.fileSystem, err = pfs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.fileSystem.Close() })
	return p
}

func guidWrite(t *testing.T, p *Project, path, data string) {
	t.Helper()
	if err := p.fileSystem.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := p.fileSystem.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

func guidAsset(t *testing.T, p *Project, kind, id, body, linked string) string {
	t.Helper()
	cat, ok := db.CategoryFromTypeName(kind)
	if !ok {
		t.Fatal(kind)
	}
	filename := id
	if filepath.Ext(filename) == "" {
		filename += cat.ExtNames()[0]
	}
	path := pfs.AsContentPath(filepath.Join(pfs.ContentFolder, "Fixtures", filename))
	guidWrite(t, p, path.String(), body)
	cfg := db.ContentConfig{ID: id, Name: id, Type: kind, LinkedId: linked}
	if err := db.WriteConfig(path.String(), cfg, p.FileSystem()); err != nil {
		t.Fatal(err)
	}
	p.cacheDatabase.IndexCachedContent(db.CachedContent{Path: path.String(), Config: cfg})
	return path.String()
}

func guidRead(t *testing.T, p *Project, path string) string {
	t.Helper()
	data, err := p.fileSystem.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestGuidValidation(t *testing.T) {
	for _, input := range []string{"", " ", ".png", "../other", "dir/name", `dir\name`, "a.b", "a.jpg", "COM1", "nul.png", "CON", "LPT9", "a#mesh=b", "x.png.png"} {
		if _, err := normalizeGuid("old.png", input); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
	for _, input := range []string{"abc_2-x", "abc_2-x.png", "ccaf96fa-a300-4218-8f3c-f55d63d11bf0"} {
		got, err := normalizeGuid("old.png", input)
		if err != nil || got != strings.TrimSuffix(input, ".png")+".png" {
			t.Fatal(input, got, err)
		}
	}
	p := guidProject(t)
	old := guidAsset(t, p, "Texture", "old.png", "pixels", "")
	guidAsset(t, p, "Texture", "second.png", "other", "")
	guidAsset(t, p, "Texture", "orphan.png", "orphan", "")
	for _, id := range []string{"second", "SECOND", "orphan", "OLD"} {
		if err := p.ChangeContentGuid("old.png", id); err == nil {
			t.Errorf("allowed collision %s", id)
		}
	}
	if err := p.ChangeContentGuid("old.png", "old"); err != nil {
		t.Fatal(err)
	}
	if guidRead(t, p, old) != "pixels" {
		t.Fatal("original changed")
	}
	if err := p.ChangeContentGuid("old.png", "unused"); err != nil {
		t.Fatal(err)
	}
}

func TestGuidOwnersAndReopen(t *testing.T) {
	p := guidProject(t)
	typ := reflect.TypeFor[referenceScanBindingData]()
	gen := &codegen.GeneratedType{RegisterKey: "binding", Type: typ, Fields: reflect.VisibleFields(typ)}
	p.entityDataMap = map[string]*codegen.GeneratedType{"binding": gen}
	const old = "orig.png"
	orig := guidAsset(t, p, "Texture", old, "pixels", old)
	stage := guidAsset(t, p, "Stage", "main", `{"Id":"main","Textures":["orig.png"],"Entities":[{"Id":"orig.png","Kids":[{"Data":[{"RegistraionKey":"binding","Fields":{"Texture":"orig.png","Target":"orig.png","Label":"orig.png"}}]}]}]}`, "")
	template := guidAsset(t, p, "Template", "box.template", `{"Id":"orig.png","Children":[{"Name":"orig.png","Textures":["orig.png","orig.png","orig.png.bak"]}]}`, "")
	mat := guidAsset(t, p, "Material", "m.material", `{"Textures":[{"Texture":"orig.png","Label":"orig.png"}],"Unknown":9007199254740993}`, old)
	toc := guidAsset(t, p, "TableOfContents", "a.toc", `{"Entries":{"orig.png":{"Name":"orig.png","Id":"orig.png"}}}`, "")
	html := guidAsset(t, p, "Html", "a.html", `<img src="orig.png" title="orig.png"><style>a{background:url('orig.png')}</style>orig.png`, "")
	css := guidAsset(t, p, "Css", "a.css", `/*url(orig.png)*/a {background:url(orig.png);content:"url(orig.png)"}`, "")
	change, err := p.ChangeContentGuidChecked(old, "next.png", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(change.Affected) != 6 || change.To != "next.png" {
		t.Fatal(change)
	}
	for path, want := range map[string][]string{
		stage:    {`"Textures":["next.png"]`, `"Texture":"next.png"`, `"Id":"orig.png"`, `"Target":"orig.png"`, `"Label":"orig.png"`},
		template: {`"Textures":["next.png","next.png","orig.png.bak"]`, `"Name":"orig.png"`},
		mat:      {`"Texture":"next.png"`, `"Label":"orig.png"`, `9007199254740993`},
		toc:      {`"Id":"next.png"`, `"Name":"orig.png"`},
		html:     {`<img src="next.png" title="orig.png"><style>a{background:url('next.png')}</style>orig.png`},
		css:      {`/*url(orig.png)*/a {background:url(next.png);content:"url(orig.png)"}`},
	} {
		data := guidRead(t, p, path)
		for _, s := range want {
			if !strings.Contains(data, s) {
				t.Errorf("%s: missing %s in %s", path, s, data)
			}
		}
	}
	if !p.fileSystem.Exists(orig) {
		t.Fatal("changing an ID must preserve the authored filename")
	}
	for _, cache := range []*db.Cache{p.CacheDatabase(), new(db.Cache)} {
		if cache != p.CacheDatabase() {
			if err := cache.Build(&p.fileSystem); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := cache.Read(old); err == nil {
			t.Fatal("old cache entry remains")
		}
		cc, err := cache.Read(change.To)
		if err != nil || cc.Id() != change.To || cc.Path != orig || guidRead(t, p, cc.ContentPath()) != "pixels" {
			t.Fatal(cc, err)
		}
		group, err := cache.ReadLinked(change.To)
		if err != nil || len(group) != 2 || group[0].Config.LinkedId != change.To {
			t.Fatal(group, err)
		}
	}
	count := len(p.cacheDatabase.List())
	if err := p.cacheDatabase.Build(&p.fileSystem); err != nil || len(p.cacheDatabase.List()) != count {
		t.Fatal("rebuilding left stale entries", err)
	}
	if err := p.ChangeContentGuid("next.png", "final"); err != nil {
		t.Fatal(err)
	}
}

func TestGuidStageAndReferences(t *testing.T) {
	p := guidProject(t)
	p.Settings.EntryPointStage = "main"
	p.Settings.EditorSettings.LatestOpenStage = "main"
	guidWrite(t, p, pfs.ProjectConfigFile, "{}")
	guidAsset(t, p, "Stage", "main", `{"Id":"main","Meshes":["old.glb#mesh=A%20B"],"Entities":[{"Id":"main"}]}`, "")
	guidAsset(t, p, "Mesh", "old.glb", "mesh", "")
	guidAsset(t, p, "Spv", "a.spv", "spv", "")
	shader := guidAsset(t, p, "Shader", "a.shader", `{"FragmentSpv":"a.spv","Name":"a.spv"}`, "")
	guidAsset(t, p, "Shader", "wind.shader", `{}`, "")
	material := guidAsset(t, p, "Material", "wind.material", `{"Shader":"a.shader","MotionShader":"wind.shader"}`, "")
	for _, pair := range [][2]string{{"main", "new_stage"}, {"old.glb", "next"}, {"a.spv", "b"}, {"wind.shader", "motion"}} {
		if err := p.ChangeContentGuid(pair[0], pair[1]); err != nil {
			t.Fatal(err)
		}
	}
	var saved Settings
	if err := json.Unmarshal([]byte(guidRead(t, p, pfs.ProjectConfigFile)), &saved); err != nil {
		t.Fatal(err)
	}
	if saved != p.Settings || saved.EntryPointStage != "new_stage" || saved.EditorSettings.LatestOpenStage != "new_stage" {
		t.Fatal(saved)
	}
	stage := guidRead(t, p, p.cacheDatabase.SourcePath("new_stage"))
	if !strings.Contains(stage, `"Id":"new_stage"`) || !strings.Contains(stage, `"Id":"main"`) || !strings.Contains(stage, "next.glb#mesh=A%20B") {
		t.Fatal(stage)
	}
	if !strings.Contains(guidRead(t, p, shader), `"FragmentSpv":"b.spv"`) {
		t.Fatal("shader missing reference")
	}
	if !strings.Contains(guidRead(t, p, material), `"MotionShader":"motion.shader"`) {
		t.Fatal("material missing motion shader reference")
	}
}

func TestGuidSpriteAndTexture(t *testing.T) {
	p := guidProject(t)
	p.ensureBuiltInEntityDataBindings()
	p.entityDataMap = bindingsByID(p.entityData)
	guidAsset(t, p, "Texture", "art", "pixels", "")
	sheet := guidAsset(t, p, "Sprite", "face", `{
		"ContentID":"face","kind":"sprite","version":1,"texture":"art","pixelsPerUnit":16,
		"layers":[{"id":"art","name":"art","texture":"art"}],
		"variations":[{"id":"art","name":"Face","layers":["art"]}],
		"regions":[
			{"id":"face","name":"art","source":[0,0,4,4],"size":[4,4]},
			{"id":"art","name":"face","source":[4,0,4,4],"size":[4,4]}
		]}`, "")
	stage := guidAsset(t, p, "Stage", "main", `{"Id":"main","Entities":[{"Data":[{"RegistraionKey":"`+sprite.BindingKey()+`","Fields":{"Sprite":"face","Region":"face"}}]}]}`, "")
	for _, tc := range []struct{ from, to, owner string }{{"art", "portrait", "face"}, {"face", "sheet", "main"}} {
		change, err := p.ChangeContentGuidChecked(tc.from, tc.to, nil)
		if err != nil || !slices.Equal(change.Affected, []string{tc.owner}) {
			t.Fatalf("changing %q: %+v %v", tc.from, change, err)
		}
	}
	raw := guidRead(t, p, sheet)
	doc, err := visual2d.DecodeSprite([]byte(raw), "sheet")
	if err != nil || doc.Layers[0].Texture != "portrait" || doc.Layers[0].ID != "art" || doc.Variations[0].Layers[0] != "art" {
		t.Fatalf("layer identity changed: %v %s", err, raw)
	}
	change := ContentGuidChange{From: "face", To: "sheet"}
	if got := string(change.rewriteMarkup([]byte(`border-image-source:url("face#face")`), false)); got != `border-image-source:url("sheet#face")` {
		t.Fatal(got)
	}
	if err != nil || doc.Texture != "portrait" || len(doc.Regions) != 2 || doc.Regions[0].ID != "face" || doc.Regions[0].Name != "art" || doc.Regions[1].ID != "art" || doc.Regions[1].Name != "face" {
		t.Fatalf("unexpected sprite edit: %s %v", raw, err)
	}
	if got := guidRead(t, p, stage); !strings.Contains(got, `"Sprite":"sheet"`) || !strings.Contains(got, `"Region":"face"`) {
		t.Fatalf("failed to preserve local region reference in %s", got)
	}
	reopened, err := db.ReadSources(p.FileSystem())
	if err != nil || reopened.SourcePath("sheet") != sheet || reopened.SourcePath("portrait") == "" {
		t.Fatal("manifest lost on reopen", err)
	}
}

func TestGuidBlockers(t *testing.T) {
	p := guidProject(t)
	path := guidAsset(t, p, "Texture", "orig.png", "original", "")
	ref := guidAsset(t, p, "Template", "tpl", `{"Textures":["orig.png"]}`, "")
	guidWrite(t, p, "src/game.go", "orig.png")
	guidWrite(t, p, "kaiju/main.go", "orig.png")
	guidAsset(t, p, "Vector", "foo.svg", `<svg><image href="orig.png"/></svg>`, "")
	guidAsset(t, p, "Effect", "foo.vfx", `{"version":1,"name":"Test","layers":[{"name":"Sparks","capacity":1,"rate":1,"lifetime":[1,1],"appearance":{"shape":"spark","texture":"orig.png","color":["#ffffff"],"size":[1]}}]}`, "")
	err := p.ChangeContentGuid("orig.png", "next")
	for _, s := range []string{"src/game.go", "kaiju/main.go", "foo.svg", "foo.vfx"} {
		if err == nil || !strings.Contains(err.Error(), s) {
			t.Fatalf("missing %s: %v", s, err)
		}
	}
	if guidRead(t, p, path) != "original" || guidRead(t, p, ref) != `{"Textures":["orig.png"]}` {
		t.Fatal("changed blocked asset")
	}
	mesh := kaiju_mesh.KaijuMesh{Material: "orig.material", Verts: make([]rendering.Vertex, 3), Indexes: []uint32{0, 1, 2}}
	data, err := mesh.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := unsupportedGuidReference("Mesh", data, "orig.material"); !ok || err != nil {
		t.Fatal(ok, err)
	}
}

type guidFailure struct {
	guidFS
	fail int
}

func (f *guidFailure) Rename(a, b string) error {
	f.fail--
	if f.fail == 0 {
		return errors.New("injected failure")
	}
	return f.guidFS.Rename(a, b)
}

func TestGuidRollback(t *testing.T) {
	// Missing staging input, each install rename, failed recovery, then
	// publication failure with all rollback operations available.
	for _, fail := range []int{0, 1, 2, 3, 4, 5, 6, -1} {
		t.Run(fmt.Sprint(fail), func(t *testing.T) {
			p := guidProject(t)
			before := []string{"asset", "config", "owner"}
			for _, name := range before {
				guidWrite(t, p, name, "original "+name)
			}
			files := []guidFile{{path: "asset", dest: "new"}, {path: "config", dest: "new.json", data: []byte("edit")}, {path: "owner", dest: "owner", data: []byte("edit")}}
			if fail == 0 {
				files = append(files, guidFile{path: "missing", dest: "missing", data: []byte("edit")})
			}
			err := commitGuidFiles(&guidFailure{&p.fileSystem, fail}, files, func() error { return errors.New("publication failed") })
			if err == nil {
				t.Fatal("expected failure")
			}
			entries, e := p.fileSystem.ReadDir(".")
			if fail == 6 {
				// The first rollback operation failed. The original owner
				// must remain available at the reported recovery path.
				backup := files[2].backup
				if backup == "" || !strings.Contains(err.Error(), backup) || guidRead(t, p, backup) != "original owner" {
					t.Fatal(err)
				}
				return
			}
			if e != nil || len(entries) != len(before) {
				t.Fatal(entries, e)
			}
			for _, entry := range entries {
				if !slices.Contains(before, entry.Name()) || guidRead(t, p, entry.Name()) != "original "+entry.Name() {
					t.Fatal(entry.Name())
				}
			}
		})
	}
}
