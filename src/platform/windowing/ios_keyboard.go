//go:build darwin

package windowing

import "sync"

type iosEdit struct {
	action TextEdit
	text   string
}

// UIKit writes on the main thread. Poll delivers edits before the next UI
// update. A different focus session invalidates even already drained edits.
type iosKeyboard struct {
	mu      sync.Mutex
	session uint64
	target  TextInputTarget
	pending []iosEdit
}

func (k *iosKeyboard) begin(target TextInputTarget) uint64 {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.target != target {
		k.session++
		k.target = target
		k.pending = nil
	}
	return k.session
}

func (k *iosKeyboard) end(target TextInputTarget) uint64 {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.target != target {
		return 0
	}
	k.target = nil
	k.pending = nil
	return k.session
}

func (k *iosKeyboard) push(session uint64, edit iosEdit) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.target != nil && session == k.session {
		k.pending = append(k.pending, edit)
	}
}

func (k *iosKeyboard) drain() {
	k.mu.Lock()
	session, edits := k.session, k.pending
	k.pending = nil
	k.mu.Unlock()
	for _, edit := range edits {
		k.mu.Lock()
		target, current := k.target, k.session
		k.mu.Unlock()
		if target == nil || current != session {
			return
		}
		target.ApplyTextEdit(edit.action, edit.text)
	}
}
