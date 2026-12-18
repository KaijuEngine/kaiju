package editor_stage_manager

import (
	"testing"

	"kaijuengine.com/engine"
)

// Sprite and tile preview callbacks skip deleted entities during activation.
func TestHistoryReactivatesPreviewHierarchy(t *testing.T) {
	m := &StageManager{host: engine.NewHost("history", nil, nil)}
	parent, child := &StageEntity{}, &StageEntity{}
	parent.Init(m.host.WorkGroup())
	child.Init(m.host.WorkGroup())
	child.SetParent(&parent.Entity)
	calls := 0
	child.OnActivate.Add(func() {
		if child.IsDeleted() || parent.IsDeleted() {
			t.Error("preview activated on a deleted hierarchy")
		}
		calls++
	})
	spawn := objectSpawnHistory{m: m, e: child}
	spawn.Undo()
	spawn.Redo()
	remove := objectDeleteHistory{m: m, entities: []*StageEntity{parent, child}}
	remove.Redo()
	remove.Undo()
	if calls != 2 {
		t.Fatal(calls)
	}
}
