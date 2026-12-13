package memento

import "testing"

type transactionChange struct {
	log  *string
	name string
}

func (c transactionChange) Redo()   { *c.log += "+" + c.name }
func (c transactionChange) Undo()   { *c.log += "-" + c.name }
func (c transactionChange) Delete() { *c.log += "!" + c.name }
func (c transactionChange) Exit()   {}

func TestNestedRollback(t *testing.T) {
	var h History
	h.Initialize(10)
	log := ""
	h.Add(transactionChange{&log, "a"})
	h.Undo()
	h.BeginTransaction()
	h.Add(transactionChange{&log, "b"})
	h.BeginTransaction()
	h.Add(transactionChange{&log, "c"})
	h.RollbackTransaction()
	h.CommitTransaction()
	h.Redo()
	if log != "-a-c-b!c!b+a" || h.IsInTransaction() || h.transactionDepth != 0 {
		t.Fatal(log)
	}
	h.BeginTransaction()
	h.CommitTransaction()
	h.Undo()
	if log != "-a-c-b!c!b+a-a" {
		t.Fatal(log)
	}
}

func TestSavePositionAfterHistoryBranch(t *testing.T) {
	var h History
	h.Initialize(2)
	log := ""
	h.Add(transactionChange{&log, "a"})
	h.SetSavePosition()
	h.Undo()
	h.Add(transactionChange{&log, "b"})
	if !h.HasPendingChanges() {
		t.Fatal("different edits at the same depth must mark the scene dirty")
	}
	h.SetSavePosition()
	h.Add(transactionChange{&log, "c"})
	h.Add(transactionChange{&log, "d"})
	h.Undo()
	h.Undo()
	if h.HasPendingChanges() {
		t.Fatal("evicting an older edit lost the save position")
	}
}
