package editor_stage_manager

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/stages"
)

func TestStageDiscoveryAfterImport(t *testing.T) {
	m, p := undiscoveredStage(t)
	fs := p.FileSystem()
	if err := fs.MkdirAll("Content", 0755); err != nil {
		t.Fatal(err)
	}
	cache := db.New()
	if err := cache.Build(fs); err != nil {
		t.Fatal(err)
	}
	saved := []stages.EntityDataBinding{
		{RegistraionKey: "controller", Fields: map[string]any{"rpm": "42", "unknown": true}},
		{RegistraionKey: "gameplay.Spinner", Fields: map[string]any{"Speed": float64(7)}},
		{RegistraionKey: "gameplay.Spinner", Fields: map[string]any{"Speed": float64(12)}},
		{RegistraionKey: "controller", Version: 1, Fields: map[string]any{"rpm": "invalid"}},
		{RegistraionKey: "missing", Version: 5, Fields: map[string]any{"items": []any{"stored", nil}}},
	}
	s := stages.Stage{Entities: []stages.EntityDescription{{Id: "parent", Children: []stages.EntityDescription{{Id: "child", DataBinding: saved}}}}}
	raw, err := json.Marshal(s.ToMinimized())
	if err != nil {
		t.Fatal(err)
	}
	cc, err := db.SaveDocument("Loading", "", raw, db.Stage{}, fs, &cache)
	if err != nil {
		t.Fatal(err)
	}
	original, err := fs.ReadFile(cc.Path)
	if err != nil {
		t.Fatal(err)
	}
	job := m.BeginBindingLoad()
	blocked := func() {
		t.Helper()
		if err := m.SaveStage(&cache, fs); !errors.Is(err, ErrStageLoading) {
			t.Fatalf("premature save: %v", err)
		}
		if raw, err := fs.ReadFile(cc.Path); err != nil || !bytes.Equal(raw, original) {
			t.Fatal("pending save changed the file")
		}
	}
	blocked()
	if err := m.LoadStage(cc.Id(), m.host, &cache, p); err != nil {
		t.Fatal(err)
	}
	blocked()
	if err := m.LoadStage(cc.Id(), m.host, &cache, p); !errors.Is(err, ErrStageLoading) {
		t.Fatalf("stage replaced: %v", err)
	}
	if err := m.ApplyStage(p, m.Snapshot()); !errors.Is(err, ErrStageLoading) {
		t.Fatal("edited pending stage")
	}
	if err := m.SetStageId("unsafe", &cache); !errors.Is(err, ErrStageLoading) {
		t.Fatal("changed stage identity during load")
	}
	if err := m.CreateTemplateFromSelected(nil, p); !errors.Is(err, ErrStageLoading) {
		t.Fatal("allowed a partial template export")
	}
	m.NewStage()
	m.Clear()
	if len(m.List()) != 2 || m.StageId() != cc.Id() {
		t.Fatal("cleared the stage during load")
	}
	child := m.List()[1]
	if got := m.Snapshot().Entities[0].Children[0].DataBinding; !reflect.DeepEqual(got, saved) || len(child.DataBindings()) != 0 {
		t.Fatalf("pending snapshot: %#v", got)
	}
	if job.Step(nil) {
		t.Fatal("finished before discovery")
	}
	catalog, err := p.DiscoverInspector(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if p.EntityData() != nil {
		t.Fatal("worker published the catalog")
	}
	p.PublishInspector(catalog)
	if err := job.Prepare(p.EntityData()); err != nil {
		t.Fatal(err)
	}
	attached := 0
	attach := func(e *StageEntity, entry *entity_data_binding.EntityDataEntry) {
		blocked()
		if e != child || len(e.DataBindings()) != 5 || entry != e.DataBindings()[attached] || entry.BoundData == nil {
			t.Fatal("partial or reordered attachment")
		}
		attached++
	}
	for i := 0; !job.Step(attach); i++ {
		if i > 20 {
			t.Fatal("restore stalled")
		}
		blocked()
	}
	if attached != 3 || m.CheckStageReady() != nil || job.Step(attach) {
		t.Fatalf("unexpected completion: %d", attached)
	}
	if err := m.SaveStage(&cache, fs); err != nil {
		t.Fatal(err)
	}
	if err := m.LoadStage(cc.Id(), m.host, &cache, p); err != nil {
		t.Fatal(err)
	}
	got := m.Snapshot().Entities[0].Children[0].DataBinding
	if len(got) != 5 || got[0].Version != 2 || got[0].Fields["speed"] != 42 || got[0].Fields["unknown"] != true || got[1].Fields["Speed"] != 7 || got[2].Fields["Speed"] != 12 || !reflect.DeepEqual(got[3:], saved[3:]) {
		t.Fatalf("round trip: %#v", got)
	}
}

func TestStageDiscoveryBeforeImportAndRetry(t *testing.T) {
	m, p := undiscoveredStage(t)
	fs := p.FileSystem()
	if err := fs.MkdirAll("Content", 0755); err != nil {
		t.Fatal(err)
	}
	cache := db.New()
	if err := cache.Build(fs); err != nil {
		t.Fatal(err)
	}
	scene := stages.Stage{}
	for i := range 300 {
		scene.Entities = append(scene.Entities, stages.EntityDescription{
			Id: fmt.Sprint(i), DataBinding: []stages.EntityDataBinding{
				{RegistraionKey: "gameplay.Spinner", Fields: map[string]any{"Speed": i}},
			},
		})
	}
	raw, err := json.Marshal(scene.ToMinimized())
	if err != nil {
		t.Fatal(err)
	}
	cc, err := db.SaveDocument("Repair", "", raw, db.Stage{}, fs, &cache)
	if err != nil {
		t.Fatal(err)
	}
	load := m.BeginBindingLoad()
	catalog, err := p.DiscoverInspector(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, corrupt := range []string{"null", "{", "{}junk", `{"Entities":[{"Id":"broken","Mesh":9}]}`} {
		if err := fs.WriteFile(cc.Path, []byte(corrupt), 0644); err != nil {
			t.Fatal(err)
		}
		if err := m.LoadStage(cc.Id(), m.host, &cache, p); err == nil || load.ImportError() == nil {
			t.Fatal("accepted malformed stage", corrupt)
		}
		if load.Prepare(catalog) == nil || load.Step(nil) || m.SaveStage(&cache, fs) == nil {
			t.Fatal("failed import unlocked the stage")
		}
		if got, err := fs.ReadFile(cc.Path); err != nil || string(got) != corrupt {
			t.Fatal("failed import overwrote stage")
		}
	}
	if err := fs.WriteFile(cc.Path, raw, 0644); err != nil {
		t.Fatal(err)
	}
	if err := m.LoadStage(cc.Id(), m.host, &cache, p); err != nil {
		t.Fatal(err)
	}
	p.PublishInspector(catalog)
	if err := load.Prepare(p.EntityData()); err != nil {
		t.Fatal(err)
	}
	entities := m.List()
	if len(entities) != len(scene.Entities) {
		t.Fatal("wrong entity count")
	}
	attached := 0
	for i := 0; load.Active(); i++ {
		if i > 2*len(entities) || m.CheckStageReady() == nil {
			t.Fatal("stalled or unlocked between batches")
		}
		load.Step(func(e *StageEntity, b *entity_data_binding.EntityDataEntry) {
			if attached == 0 {
				for _, other := range entities {
					if len(other.DataBindings()) != 1 {
						t.Fatal("renderer could see incomplete peer")
					}
				}
			}
			if e != entities[attached] || b.FieldValueByName("Speed") != attached {
				t.Fatal("wrong entity or field", attached)
			}
			attached++
		})
	}
	if attached != len(entities) || load.ImportError() != nil || m.CheckStageReady() != nil {
		t.Fatal("retry did not restore all bindings")
	}
	if err := m.LoadStage("missing", m.host, &cache, p); err == nil || m.CheckStageReady() != nil || len(m.List()) != len(entities) || m.List()[0] != entities[0] {
		t.Fatal("a later failed open damaged the restored stage")
	}
}

func TestStageDiscoveryThousandCustomComponents(t *testing.T) {
	m, p := undiscoveredStage(t)
	const count = 1000
	var src strings.Builder
	src.WriteString("package gameplay\nimport \"kaijuengine.com/engine\"\n")
	desc := stages.EntityDescription{Id: "root"}
	for i := 0; i < count; i++ {
		fmt.Fprintf(&src, "type Custom%d struct{Value int}\nfunc (*Custom%d) Init(*engine.Entity,*engine.Host){}\n", i, i)
		desc.DataBinding = append(desc.DataBinding, stages.EntityDataBinding{RegistraionKey: fmt.Sprintf("gameplay.Custom%d", i), Fields: map[string]any{"Value": i}})
	}
	if err := p.FileSystem().WriteFile("src/gameplay/custom.go", []byte(src.String()), 0644); err != nil {
		t.Fatal(err)
	}
	job := m.BeginBindingLoad()
	// Run the actual Go loader concurrently with the scene import. Join the
	// worker before reading the result, including on the error path.
	var catalog []codegen.GeneratedType
	var scanErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		catalog, scanErr = p.DiscoverInspector(t.Context())
	}()
	e, err := m.importEntityByDescription(m.host, p, nil, &desc)
	<-done
	if err != nil || scanErr != nil {
		t.Fatalf("import %v, discovery %v", err, scanErr)
	}
	if p.EntityData() != nil || len(e.DataBindings()) != 0 || !errors.Is(m.CheckStageReady(), ErrStageLoading) {
		t.Fatal("worker changed live state")
	}
	p.PublishInspector(catalog)
	if err := job.Prepare(p.EntityData()); err != nil {
		t.Fatal(err)
	}
	// An unrelated registry refresh cannot change the in-flight snapshot.
	p.LoadBuiltInBindings()
	attached, frames := 0, 0
	for job.Active() {
		frames++
		if frames > count*2+2 {
			t.Fatal("stalled")
		}
		if err := m.CheckStageReady(); !errors.Is(err, ErrStageLoading) {
			t.Fatal("save unlocked between batches")
		}
		if n := len(e.DataBindings()); n != 0 && n != count {
			t.Fatalf("partial publication: %d", n)
		}
		job.Step(func(target *StageEntity, b *entity_data_binding.EntityDataEntry) {
			if target != e || len(e.DataBindings()) != count || b.Gen.RegisterKey != desc.DataBinding[attached].RegistraionKey || b.FieldValueByName("Value") != attached || m.CheckStageReady() == nil {
				t.Fatalf("bad attachment %d", attached)
			}
			attached++
		})
	}
	if attached != count || frames < 16 || m.CheckStageReady() != nil {
		t.Fatalf("attached %d in %d frames", attached, frames)
	}
}

func TestStageDiscoveryFailureAndSupersession(t *testing.T) {
	m, p := undiscoveredStage(t)
	stale := m.BeginBindingLoad()
	job := m.BeginBindingLoad()
	if stale.Active() || stale.Prepare(nil) == nil || stale.Step(nil) {
		t.Fatal("stale job accepted")
	}
	cache := db.New()
	if err := m.LoadStage("missing", m.host, &cache, p); err == nil {
		t.Fatal("loaded missing stage")
	}
	if job.Prepare(nil) == nil || job.Step(nil) || m.SaveStage(nil, nil) == nil {
		t.Fatal("failed import could be saved")
	}
	m.NewStage()
	if err := job.Prepare(nil); err != nil {
		t.Fatal(err)
	}
	if !job.Step(nil) || m.CheckStageReady() != nil {
		t.Fatal("empty stage did not finish")
	}
}
