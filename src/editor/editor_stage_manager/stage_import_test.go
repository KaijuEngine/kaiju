package editor_stage_manager

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"

	"kaijuengine.com/engine/stages"
	sprite "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
)

func TestStageMeshGroups(t *testing.T) {
	entities := []stages.EntityDescription{
		{Mesh: "tree#mesh=leaves", Children: []stages.EntityDescription{{Mesh: "rock"}, {Mesh: "tree#mesh=trunk"}}},
		{Mesh: "rock"}, {}, {Mesh: "tree#mesh=leaves"}, {Mesh: "tree"},
	}
	want := [][]string{{"tree#mesh=leaves", "tree#mesh=trunk", "tree"}, {"rock"}}
	if got := stageMeshGroups(entities); !reflect.DeepEqual(got, want) {
		t.Fatalf("grouped mesh references %v, want %v", got, want)
	}
}

func TestStageImportPublishesSpriteBindingsForPreview(t *testing.T) {
	m, p := undiscoveredStage(t)
	p.LoadBuiltInBindings()
	var changes []string
	m.OnBindingsReplaced.Add(func(change BindingReplacement) {
		for _, old := range change.Previous {
			changes = append(changes, fmt.Sprint("-", old.FieldValueByName("TextureId")))
		}
		e := change.Entity
		if e.Parent == nil || e.Transform.Position() != matrix.Vec3One() {
			t.Fatal("sprite published before hierarchy and transform")
		}
		for _, entry := range e.DataBindings() {
			changes = append(changes, fmt.Sprint("+", entry.FieldValueByName("TextureId")))
		}
	})
	m.AddEntity("Parent", matrix.Vec3One())
	stage := m.Snapshot()
	stage.Entities[0].Children = []stages.EntityDescription{{
		Id: "child", Position: matrix.Vec3One(), Scale: matrix.Vec3One(),
		DataBinding: []stages.EntityDataBinding{{
			RegistraionKey: sprite.BindingKey(), Fields: map[string]any{"TextureId": "first"},
		}},
	}}
	apply := func() {
		t.Helper()
		// Refresh live descriptions independently of the edited snapshot.
		m.Snapshot()
		m.history.BeginTransaction()
		if err := m.ApplyStage(p, stage); err != nil {
			t.Fatal(err)
		}
		m.history.CommitTransaction()
		stage = m.Snapshot()
	}
	apply()
	stage.Entities[0].Children[0].Name = "Renamed"
	apply() // No binding change.
	stage.Entities[0].Children[0].DataBinding[0].Fields = map[string]any{"TextureId": "second"}
	apply()
	m.history.Undo()
	m.history.Redo()
	stage = m.Snapshot()
	stage.Entities[0].Children[0].DataBinding = nil
	apply()
	want := []string{"+first", "-first", "+second", "-second", "+first", "-first", "+second", "-second"}
	if !reflect.DeepEqual(changes, want) {
		t.Fatalf("preview lifecycle = %v, want %v", changes, want)
	}
}

func TestStageImportCancellationRestoresExistingStage(t *testing.T) {
	m, p := bindingTestStage(t)
	root := m.AddEntity("Existing", matrix.Vec3One())
	m.history.SetSavePosition()
	before := m.Snapshot()
	after := m.Snapshot()
	after.Entities[0].Name = "Changed"
	for i := range 100 {
		child := stages.EntityDescription{Id: fmt.Sprint(i), Name: "Child", Scale: matrix.Vec3One()}
		after.Entities[0].Children = append(after.Entities[0].Children, child)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	spawned := 0
	m.OnEntitySpawn.Add(func(*StageEntity) {
		spawned++
		if spawned == 30 {
			cancel()
		}
	})
	m.history.BeginTransaction()
	err := m.ApplyStageContext(ctx, p, after, NewStageImport(before, after))
	m.history.RollbackTransaction()
	if !errors.Is(err, context.Canceled) || spawned != 30 {
		t.Fatalf("expected cancellation at 30, spawned %d, got %v", spawned, err)
	}
	if m.history.HasPendingChanges() || m.history.IsInTransaction() || !reflect.DeepEqual(m.Snapshot(), before) {
		t.Fatal("rollback changed the previous Stage or undo history")
	}
	if len(m.List()) != 1 || m.List()[0] != root {
		t.Fatal("rollback replaced the existing entity")
	}
}

func TestStageImportSharedMeshesAndEarlyCancel(t *testing.T) {
	var after stages.Stage
	for i := range drawsPerFrame {
		after.Entities = append(after.Entities, stages.EntityDescription{
			Id: fmt.Sprint(i), Mesh: "shared", Textures: []string{"shared-texture"},
		})
	}
	task := NewStageImport(stages.Stage{}, after)
	if len(task.pending) != 1 || len(task.textures) != 1 {
		t.Fatal("expected one prepare step per distinct asset")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if ready, err := task.Prepare(ctx, nil); ready || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled preparation: ready=%t err=%v", ready, err)
	}
	if unchanged := NewStageImport(after, after); unchanged.ready != nil {
		t.Fatal("unchanged scene should not start a bulk import")
	}
}

type blockingMeshDatabase struct {
	assets.Database
	started, release chan struct{}
}

func (db *blockingMeshDatabase) Read(string) ([]byte, error) {
	close(db.started)
	<-db.release
	return nil, errors.New("delayed read")
}

func TestStageImportDoesNotWaitForRead(t *testing.T) {
	db := &blockingMeshDatabase{started: make(chan struct{}), release: make(chan struct{})}
	host := engine.NewHost("prepare", nil, db)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	task := &StageImport{ready: make(map[string]stageMesh), pending: []string{"slow-mesh"}}
	polled := make(chan bool, 1)
	go func() {
		ready, err := task.Prepare(ctx, host)
		polled <- !ready && err == nil
	}()
	defer close(db.release)
	select {
	case <-db.started:
	case <-time.After(5 * time.Second):
		t.Fatal("read did not start")
	}
	select {
	case ok := <-polled:
		if !ok {
			t.Fatal("poll reported completion while read blocked")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("editor blocked on read")
	}
	cancel()
	if ready, err := task.Prepare(ctx, host); ready || !errors.Is(err, context.Canceled) {
		t.Fatalf("ready=%v err=%v", ready, err)
	}
}

func TestDetachedStageImport(t *testing.T) {
	m, p := bindingTestStage(t)
	root := m.AddEntity("Parent", matrix.Vec3One())
	m.history.SetSavePosition()
	before, after := m.Snapshot(), m.Snapshot()
	for i := range entitiesPerFrame + 1 {
		child := stages.EntityDescription{Id: fmt.Sprint(i), Name: "Child", Position: matrix.Vec3One(), Scale: matrix.Vec3One()}
		after.Entities[0].Children = append(after.Entities[0].Children, child)
	}
	task := NewStageImport(before, after)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if ready, err := task.PrepareEntities(ctx, m, p); ready || err != nil || len(task.entities) == 0 || len(task.entities) > entitiesPerFrame {
		t.Fatalf("first batch: ready=%v err=%v entities=%d", ready, err, len(task.entities))
	}
	cancel()
	if ready, err := task.PrepareEntities(ctx, m, p); ready || !errors.Is(err, context.Canceled) {
		t.Fatalf("ready=%v err=%v", ready, err)
	}
	if len(m.List()) != 1 || m.history.HasPendingChanges() || !reflect.DeepEqual(before, m.Snapshot()) {
		t.Fatal("preparation changed live stage")
	}

	task = NewStageImport(before, after)
	for {
		ready, err := task.PrepareEntities(t.Context(), m, p)
		if err != nil {
			t.Fatal(err)
		}
		if ready {
			break
		}
	}
	child := task.entities["0"]
	m.history.BeginTransaction()
	if err := m.ApplyStageContext(t.Context(), p, after, task); err != nil {
		t.Fatal(err)
	}
	m.history.CommitTransaction()
	if len(m.List()) != entitiesPerFrame+2 || m.List()[1] != child || child.Parent != &root.Entity || child.Transform.Position() != matrix.Vec3One() {
		t.Fatal("prepared child was not attached correctly")
	}
	m.history.Undo()
	if !reflect.DeepEqual(before, m.Snapshot()) {
		t.Fatal("undo did not restore the stage")
	}
}
