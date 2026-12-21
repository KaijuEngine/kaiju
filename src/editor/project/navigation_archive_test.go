package project

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"

	"kaijuengine.com/build"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/navigation/navasset"
	data "kaijuengine.com/engine_entity_data/engine_entity_data_navigation"
	phys "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	"kaijuengine.com/matrix"
)

func TestStageNavigationProducts(t *testing.T) {
	p := guidProject(t)
	root := p.FileSystem()
	t.Chdir(root.Name())
	for _, dir := range []string{"src", "build", "database/stock", "Content"} {
		if err := root.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	p.ensureBuiltInEntityDataBindings()
	p.Settings.EntryPointStage = "level"
	bind := func(v any, fields map[string]any) stages.EntityDataBinding {
		return stages.EntityDataBinding{RegistraionKey: pod.QualifiedNameForLayout(v), Fields: fields}
	}
	s := stages.Stage{Id: "level", Entities: []stages.EntityDescription{
		{Id: "world", Scale: matrix.Vec3One(), DataBinding: []stages.EntityDataBinding{bind(data.NavigationSettings{}, nil)}},
		{Id: "ground", Scale: matrix.Vec3One(), Position: matrix.Vec3{0, -1, 0}, DataBinding: []stages.EntityDataBinding{
			bind(phys.Box3DBodyEntityData{}, map[string]any{"Extent": matrix.Vec3{14, 1, 3}}),
			bind(data.NavigationSurface{}, map[string]any{"Source": "collision"}),
		}},
		{Id: "gate", Position: matrix.Vec3{0, .5, 0}, Scale: matrix.Vec3{1, 2, 9}, DataBinding: []stages.EntityDataBinding{bind(data.NavigationSilhouette{}, nil)}},
	}}
	save := func() error {
		raw, err := json.Marshal(s.ToMinimized())
		if err != nil {
			t.Fatal(err)
		}
		_, err = db.SaveDocument("Level", "level", raw, db.Stage{}, root, &p.cacheDatabase)
		return err
	}
	if err := save(); err != nil {
		t.Fatal(err)
	}
	index := ".kaiju/" + navasset.Key("level")
	before, err := root.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	s.Entities[2].DataBinding[0].Fields = map[string]any{"Disabled": true}
	if err := save(); err != nil {
		t.Fatal(err)
	}
	if after, _ := root.ReadFile(index); !bytes.Equal(before, after) {
		t.Fatal("dynamic cut invalidated rest mesh")
	}
	s.Entities[0].DataBinding[0].Fields = map[string]any{"Budget": -1}
	if err := save(); err == nil {
		t.Fatal("saved invalid navigation settings")
	}
	if err := root.WriteFile(index, []byte("truncated"), 0644); err != nil {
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
	for _, reader := range []assets.Database{debug, archive} {
		b, err := reader.Read(navasset.Key("level"))
		if err != nil || !bytes.Equal(b, before) {
			t.Fatalf("%T wrong product: %v", reader, err)
		}
		raw, err := reader.Read("level")
		if err != nil {
			t.Fatal(err)
		}
		var stage stages.Stage
		if reader == archive {
			stage, err = stages.ArchiveDeserializer(raw)
		} else {
			stage, err = stages.DecodeJSON(raw)
		}
		if err != nil {
			t.Fatal(err)
		}
		if len(stage.Entities) != 3 || len(stage.Entities[2].DataBinding)+len(stage.Entities[2].RawDataBinding) != 1 {
			t.Fatalf("%T lost navigation bindings", reader)
		}
		// The loader uses field maps in debug and typed POD in release.
		if build.Debug == (reader == archive) {
			continue
		}
		host := engine.NewHost("nav", nil, reader)
		n := stage.Load(host).Navigation
		if err := n.Error(); err != nil {
			t.Fatalf("%T stage load: %v", reader, err)
		}
		rt := n.Runtime()
		id, err := rt.Request(nav.Position{-8, 0, 0}, nav.Position{8, 0, 0}, "walker")
		if err != nil {
			t.Fatal(err)
		}
		for i, want := range []nav.PathStatus{nav.Ready, nav.Blocked, nav.Ready} {
			if i > 0 && !n.SetSilhouette("gate", i == 1) {
				t.Fatal("missing gate")
			}
			if err := rt.ApplyChanges(); err != nil {
				t.Fatal(err)
			}
			rt.Step(512)
			if got := rt.Result(id).Status; got != want {
				t.Fatalf("%T route %d: got %s want %s", reader, i, got, want)
			}
		}
		host.Physics().Destroy()
	}
	if err := db.Delete("level", root, &p.cacheDatabase); err != nil || root.Exists(index) {
		t.Fatalf("delete left index: %v", err)
	}
}
