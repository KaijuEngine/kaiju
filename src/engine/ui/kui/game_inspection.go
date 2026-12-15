// Copyright (c) 2015-present Brent Farris. MIT License.
package kui

import (
	"slices"
	"sync"
	"weak"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
)

// Instrumented builds only. Keep enough history to recognize actions that
// close their own dialog, without retaining a document or any binding data.
type GameAction struct {
	Sequence uint64 `json:"sequence"`
	Instance uint64 `json:"instance"`
	Asset    string `json:"asset"`
	Name     string `json:"name"`
	Path     string `json:"path"`
}
type GameScreen struct {
	Instance uint64
	Asset    string
	Document weak.Pointer[document.Document]
}
type gameTrace struct {
	sync.Mutex
	next, sequence uint64
	screens        []GameScreen
	actions        []GameAction
}

var traces sync.Map // *engine.Host -> *gameTrace

func loadInstrumented(manager *ui.Manager, id string, r *Result, actions map[string]func(*document.Element)) *document.Document {
	host := manager.Host
	raw, ok := traces.LoadOrStore(host, &gameTrace{})
	if !ok {
		host.OnClose.Add(func() { traces.Delete(host) })
	}
	trace := raw.(*gameTrace)
	trace.Lock()
	trace.next++
	instance := trace.next
	trace.Unlock()
	handlers := make(map[string]func(*document.Element), len(r.Actions))
	for _, name := range r.Actions {
		handler := actions[name]
		handlers[name] = func(e *document.Element) {
			path := e.Attribute("data-kui-path")
			handler(e)
			trace.Lock()
			defer trace.Unlock()
			trace.sequence++
			if len(trace.actions) == 64 {
				trace.actions = slices.Delete(trace.actions, 0, 1)
			}
			trace.actions = append(trace.actions, GameAction{trace.sequence, instance, id, name, path})
		}
	}
	doc := markup.DocumentFromHTMLStringStandard(manager, r.HTML, "", "", nil, handlers, nil)
	trace.Lock()
	defer trace.Unlock()
	trace.prune()
	trace.screens = append(trace.screens, GameScreen{instance, id, weak.Make(doc)})
	return doc
}

func (t *gameTrace) prune() {
	t.screens = slices.DeleteFunc(t.screens, func(screen GameScreen) bool {
		doc := screen.Document.Value()
		return doc == nil || len(doc.Elements) == 0
	})
}

// GameInspection must be called on the host thread between UI updates.
// The cursor is monotonic per host even when screens are reopened.
func GameInspection(host *engine.Host) ([]GameScreen, []GameAction, uint64) {
	raw, ok := traces.Load(host)
	if !ok {
		return nil, nil, 0
	}
	trace := raw.(*gameTrace)
	trace.Lock()
	defer trace.Unlock()
	trace.prune()
	return slices.Clone(trace.screens), slices.Clone(trace.actions), trace.sequence
}
