package editor_stage_manager

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"kaijuengine.com/engine/stages"
	"kaijuengine.com/matrix"
)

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
