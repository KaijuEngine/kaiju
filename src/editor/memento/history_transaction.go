/******************************************************************************/
/* history_transaction.go                                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package memento

type HistoryTransaction struct {
	stack []Memento
	label string
}

func (h *HistoryTransaction) HistoryLabel() string {
	if h.label != "" {
		return h.label
	}
	// Changes such as selection should only name an otherwise unnamed edit.
	var fallback string
	for _, m := range h.stack {
		if label := historyLabel(m); label != "" {
			if _, secondary := m.(interface{ SecondaryHistoryChange() }); !secondary {
				return label
			}
			fallback = label
		}
	}
	return fallback
}

func (h *HistoryTransaction) Undo() {
	for i := len(h.stack) - 1; i >= 0; i-- {
		h.stack[i].Undo()
	}
}

func (h *HistoryTransaction) Redo() {
	for i := range h.stack {
		h.stack[i].Redo()
	}
}

func (h *HistoryTransaction) Delete() {
	for i := len(h.stack) - 1; i >= 0; i-- {
		h.stack[i].Delete()
	}
}

func (h *HistoryTransaction) Exit() {
	for i := range h.stack {
		h.stack[i].Exit()
	}
}
