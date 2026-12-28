/******************************************************************************/
/* history.go                                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package memento

import (
	"reflect"

	"kaijuengine.com/klib"
	"kaijuengine.com/platform/profiler/tracing"
)

type History struct {
	revision         uint64
	undoStack        []Memento
	transaction      *HistoryTransaction
	position         int
	limit            int
	savedPosition    int
	transactionDepth int
	lockAdditions    int
}

// Revision changes on committed edits, undo, redo and save points. Unlike
// position it also distinguishes edits at the history limit or on a new branch.
func (h *History) Revision() uint64 { return h.revision }

// Initialize sets the max number of undo entries that the history will retain.
func (h *History) Initialize(limit int) { h.limit = limit }

// LockAdditions prevents new mementos from being added to the history.
func (h *History) LockAdditions() { h.lockAdditions++ }

// UnlockAdditions re-enables adding new mementos after a lock.
func (h *History) UnlockAdditions() { h.lockAdditions-- }

func (h *History) AreAdditionsLocked() bool { return h.lockAdditions > 0 }

// IsInTransaction reports whether a history transaction is currently active.
func (h *History) IsInTransaction() bool { return h.transaction != nil }

// BeginTransaction starts a new transaction. Subsequent Add calls will be
// queued in the transaction until it is committed or cancelled. If committed
// all of the undos will be joined together into a single undo/redo operation.
// You should start a transaction when calling common methods that would create
// their own internal history.
//
// For example, when you delete selected entities, the clear function is called
// on the selection (to update UI, visuals, and other things). This clear call
// will generate history, thus creating 2 history entries (clear and delete). By
// starting a transaction, both of those will be within the same undo/redo call.
func (h *History) BeginTransaction() {
	if h.transaction == nil {
		h.transaction = &HistoryTransaction{}
	}
	h.transactionDepth++
}

// BeginNamedTransaction groups changes under one Undo/Redo label.
// When transactions nest, the outermost command owns the label.
func (h *History) BeginNamedTransaction(label string) {
	h.BeginTransaction()
	if h.transactionDepth == 1 {
		h.transaction.label = label
	}
}

// CommitTransaction finalizes the current transaction, adding all queued
// mementos to the history as a single atomic operation.
func (h *History) CommitTransaction() {
	if h.transaction == nil {
		return
	}
	h.transactionDepth--
	if h.transactionDepth == 0 {
		if h.transaction != nil {
			t := h.transaction
			h.transaction = nil
			if len(t.stack) > 0 {
				h.Add(t)
			}
		}
	}
}

// CancelTransaction aborts the current transaction, discarding any queued
// mementos.
func (h *History) CancelTransaction() {
	h.transaction = nil
	h.transactionDepth = 0
}

// RollbackTransaction reverses all nested changes before releasing their resources.
func (h *History) RollbackTransaction() {
	t := h.transaction
	if t == nil {
		return
	}
	h.CancelTransaction()
	h.LockAdditions()
	defer h.UnlockAdditions()
	t.Undo()
	t.Delete()
}

// Add inserts a new memento into the history. If a transaction is active, the
// memento is queued instead of being added immediately.
func (h *History) Add(m Memento) {
	defer tracing.NewRegion("History.Add").End()
	if h.AreAdditionsLocked() {
		return
	}
	if h.IsInTransaction() {
		h.transaction.stack = append(h.transaction.stack, m)
		return
	}

	h.revision++
	if h.savedPosition > h.position {
		h.savedPosition = -1
	}
	for i := len(h.undoStack) - 1; i >= h.position; i-- {
		h.undoStack[i].Delete()
	}
	h.undoStack = h.undoStack[:h.position]
	h.undoStack = append(h.undoStack, m)
	h.position++
	if h.position > h.limit {
		h.position = h.limit
		if h.savedPosition >= 0 {
			h.savedPosition--
		}
		h.undoStack[0].Exit()
		h.undoStack = h.undoStack[1:]
	}
}

func (h *History) Last() (Memento, bool) {
	if h.position == 0 {
		return nil, false
	}
	return h.undoStack[h.position-1], true
}

// AddOrReplaceLast inserts a new memento into the history. If the most recent
// memento (the one at h.position‑1) has the same concrete type as the supplied
// memento, it is replaced instead of creating a new entry. This is useful for
// collapsing consecutive operations of the same kind (e.g. repeated brush
// strokes) into a single undo step.
func (h *History) AddOrReplaceLast(m Memento) {
	defer tracing.NewRegion("History.AddOrReplaceLast").End()
	if h.AreAdditionsLocked() {
		return
	}
	if h.IsInTransaction() {
		h.transaction.stack = append(h.transaction.stack, m)
		return
	}

	if h.position > 0 {
		lastIdx := h.position - 1
		last := h.undoStack[lastIdx]
		if reflect.TypeOf(last) == reflect.TypeOf(m) {
			last.Delete()
			if h.savedPosition == h.position {
				h.savedPosition = -1
			}
			h.revision++
			h.undoStack[lastIdx] = m
			return
		}
	}
	h.Add(m)
}

// HistoryLabels describes the next available operations without executing them.
// An empty string leaves the caller's generic Undo or Redo label intact.
func (h *History) HistoryLabels() (undo, redo string) {
	if h.position > 0 {
		undo = historyLabel(h.undoStack[h.position-1])
	}
	if h.position < len(h.undoStack) {
		redo = historyLabel(h.undoStack[h.position])
	}
	return
}

func historyLabel(m Memento) string {
	if named, ok := m.(interface{ HistoryLabel() string }); ok {
		return named.HistoryLabel()
	}
	return ""
}

// Undo reverts the most recent memento, moving the current position back.
func (h *History) Undo() {
	defer tracing.NewRegion("History.Undo").End()
	h.LockAdditions()
	defer h.UnlockAdditions()
	if h.position == 0 {
		return
	}
	h.revision++
	h.position--
	m := h.undoStack[h.position]
	m.Undo()
}

// Redo reapplies the next memento in the stack, moving the position forward.
func (h *History) Redo() {
	defer tracing.NewRegion("History.Redo").End()
	h.LockAdditions()
	defer h.UnlockAdditions()
	if h.position == len(h.undoStack) {
		return
	}
	m := h.undoStack[h.position]
	h.revision++
	m.Redo()
	h.position++
}

// Clear removes all mementos from the history and resets the position.
func (h *History) Clear() {
	defer tracing.NewRegion("History.Clear").End()
	h.LockAdditions()
	defer h.UnlockAdditions()
	for i := 0; i < len(h.undoStack); i++ {
		h.undoStack[i].Exit()
	}
	h.undoStack = klib.RemakeSlice(h.undoStack)
	h.revision++
	h.position = 0
	h.savedPosition = 0
}

// SetSavePosition records the current position as the saved state.
func (h *History) SetSavePosition() {
	h.revision++
	h.savedPosition = h.position
}

// HasPendingChanges reports whether the history has changes since the last
// saved position.
func (h *History) HasPendingChanges() bool { return h.savedPosition != h.position }
