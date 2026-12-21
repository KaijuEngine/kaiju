//go:build darwin

package windowing

import "testing"

type keyboardReceiver struct {
	edits []iosEdit
	next  func()
}

func (r *keyboardReceiver) ApplyTextEdit(action TextEdit, text string) {
	r.edits = append(r.edits, iosEdit{action, text})
	if r.next != nil {
		r.next()
	}
}

func TestIOSKeyboardSessions(t *testing.T) {
	var q iosKeyboard
	first, second := &keyboardReceiver{}, &keyboardReceiver{}
	a := q.begin(first)
	q.push(a, iosEdit{TextInsert, "é水"})
	if q.begin(first) != a {
		t.Fatal("repeated focus lost input")
	}
	q.push(a, iosEdit{TextBackspace, ""})
	first.next = func() { q.begin(second) }
	q.drain()
	if len(first.edits) != 1 || first.edits[0].text != "é水" || len(second.edits) != 0 {
		t.Fatal("edit crossed focus change", first.edits, second.edits)
	}
	b := q.begin(second)
	if q.end(first) != 0 || b == a {
		t.Fatal("stale blur dismissed new field")
	}
	q.push(a, iosEdit{TextDismiss, ""})
	q.push(b, iosEdit{TextInsert, "23"})
	q.push(b, iosEdit{TextDone, ""})
	q.drain()
	if len(second.edits) != 2 || second.edits[0].text != "23" || second.edits[1].action != TextDone {
		t.Fatal(second.edits)
	}
	q.push(b, iosEdit{TextInsert, "late"})
	q.end(second)
	q.begin(second)
	q.drain()
	if len(second.edits) != 2 {
		t.Fatal("late edit reached refocused field")
	}
}
