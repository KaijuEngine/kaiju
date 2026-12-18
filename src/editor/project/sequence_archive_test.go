package project

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/sequence"
	runtimeSequence "kaijuengine.com/engine_entity_data/engine_entity_data_sequence"
	"kaijuengine.com/matrix"
)

func TestSequenceStageArchive(t *testing.T) {
	p := guidProject(t)
	fs := p.FileSystem()
	t.Chdir(fs.Name())
	for _, dir := range []string{"Content", "build", "database/stock", "src"} {
		if err := fs.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.cacheDatabase.Build(fs); err != nil {
		t.Fatal(err)
	}
	p.ensureBuiltInEntityDataBindings()
	const raw = `{"root":"main","clips":[{"id":"main","name":"Opening","duration":2,"mode":"once","speed":1,"children":[{"clip":"move","target":"actor","start":1,"speed":2}]},{"id":"move","name":"Move","duration":2,"mode":"once","speed":1,"tracks":[{"property":"transform.position","keys":[{"time":0,"value":[0,0,0]},{"time":2,"value":[8,0,0]}]}]}]}`
	binding := stages.EntityDataBinding{RegistraionKey: sequence.BindingKey, Fields: map[string]any{"Sequence": raw}}
	stage := stages.Stage{Id: "entry", Entities: []stages.EntityDescription{
		{Id: "controller", Name: "Controller", Scale: matrix.Vec3One(), DataBinding: []stages.EntityDataBinding{binding}},
		{Id: "actor", Name: "Actor", Scale: matrix.Vec3One()},
	}}
	data, err := json.Marshal(stage.ToMinimized())
	if err != nil {
		t.Fatal(err)
	}
	p.Settings.EntryPointStage = stage.Id
	guidAsset(t, p, "Stage", stage.Id, string(data), "")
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
	archive, err := assets.NewArchiveDatabase(filepath.Join(fs.Name(), "build", "game.dat"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	data, err = archive.Read(stage.Id)
	if err != nil {
		t.Fatal(err)
	}
	var saved stages.Stage
	if err = pod.NewDecoder(bytes.NewReader(data)).Decode(&saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Entities) != 2 || len(saved.Entities[0].RawDataBinding) != 1 {
		t.Fatal("sequence controller missing from archive")
	}
	h := engine.NewHost("sequence", nil, nil)
	controller, actor := h.NewEntity(), h.NewEntity()
	h.SetEntityId(controller, "controller")
	h.SetEntityId(actor, "actor")
	var load engine.ComponentLoad
	if !load.Bind(h, controller, saved.Entities[0].RawDataBinding[0]) {
		t.Fatal("binding could not load")
	}
	load.Finish(h)
	player := runtimeSequence.SequenceFor(controller)
	if player == nil {
		t.Fatal("sequence unavailable")
	}
	if err = player.Seek(1.5); err != nil || actor.Transform.Position() != (matrix.Vec3{4, 0, 0}) {
		t.Fatal(err, actor.Transform.Position())
	}
}
