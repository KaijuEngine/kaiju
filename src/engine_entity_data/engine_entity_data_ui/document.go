// Package engine_entity_data_ui attaches an authored screen to a Stage entity.
package engine_entity_data_ui

import (
	"encoding/json"
	"fmt"
	"log/slog"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/kui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/engine_entity_data/content_id"
	sequence "kaijuengine.com/engine_entity_data/engine_entity_data_sequence"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

type UIDocumentEntityData struct {
	Document       content_id.Kui `tip:"Choose the screen to load from UI Studio. Sequence tracks address elements by HTML ID."`
	Data           string         `tip:"Optional JSON object of KUI properties, including localized strings. Empty uses the document defaults."`
	StartHidden    bool           `tip:"Hide the screen until the first sequence sample or an explicit Show call."`
	NextAction     string         `tip:"Input action to focus the next control, for example a gamepad D-pad binding. Tab works by default."`
	PreviousAction string         `tip:"Input action to focus the previous control. Shift+Tab works by default."`
	ConfirmAction  string         `tip:"Input action to activate the focused control. Enter works by default."`
	CancelAction   string         `tip:"Input action to dismiss the current modal. Escape works by default."`
}

func init()              { engine.RegisterEntityData(UIDocumentEntityData{}) }
func BindingKey() string { return pod.QualifiedNameForLayout(UIDocumentEntityData{}) }

// Screen exposes the live document on an entity. Game components can listen
// for declared actions and decide when to skip a line or change the scene.
type Screen struct {
	Document *document.Document
	*kui.Presentation
	OnAction events.EventWithArg[Action]
	owner    *engine.Entity
	hidden   bool
}

// Show exposes the screen when its Stage entity is active.
func (s *Screen) Show() {
	s.hidden = false
	if s.owner.IsActive() {
		s.Document.Activate()
	}
}

// Hide suspends painting and input until Show or the next sequence sample.
func (s *Screen) Hide() {
	s.hidden = true
	s.Document.Deactivate()
}

func (s *Screen) ApplyPresentation(id, property string, progress matrix.Float) error {
	if err := s.Presentation.ApplyPresentation(id, property, progress); err != nil {
		return err
	}
	if s.hidden {
		s.Show()
	}
	return nil
}

type Action struct {
	Name    string
	Element *document.Element
}

func Current(e *engine.Entity) *Screen {
	for _, data := range e.NamedData(BindingKey()) {
		if s, ok := data.(*Screen); ok {
			return s
		}
	}
	return nil
}

func (d UIDocumentEntityData) Properties() (map[string]any, error) {
	if d.Data == "" {
		return nil, nil
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(d.Data), &data); err != nil || data == nil {
		return nil, fmt.Errorf("UI Data must be a JSON object")
	}
	return data, nil
}

func (d UIDocumentEntityData) Init(e *engine.Entity, h *engine.Host) {
	if d.Document == "" || h.Window == nil {
		return
	}
	if err := d.attach(e, h); err != nil {
		slog.Error("could not load Stage UI", "document", d.Document, "error", err)
	}
}

func (d UIDocumentEntityData) attach(e *engine.Entity, h *engine.Host) error {
	data, err := d.Properties()
	if err != nil {
		return err
	}
	manager := new(ui.Manager)
	manager.Init(h)
	screen := &Screen{owner: e, hidden: d.StartHidden}
	doc, err := kui.LoadWithHandler(manager, string(d.Document), data, func(name string, elm *document.Element) {
		screen.OnAction.Execute(Action{name, elm})
	})
	if err != nil {
		manager.Shutdown()
		return err
	}
	screen.Document = doc
	screen.Presentation = kui.NewPresentation(doc)
	e.AddNamedData(BindingKey(), screen)
	cancel := sequence.BindPresentation(e, screen)
	e.OnActivate.Add(func() {
		if !screen.hidden {
			doc.Activate()
		}
	})
	e.OnDeactivate.Add(doc.Deactivate)
	if d.StartHidden || !e.IsActive() {
		doc.Deactivate()
	}
	var stop func()
	if d.NextAction != "" || d.PreviousAction != "" || d.ConfirmAction != "" || d.CancelAction != "" {
		stop = h.AddAnimationUpdate(func(float64) {
			if e.IsActive() {
				d.navigate(doc, h.Input)
			}
		})
	}
	e.OnDestroy.Add(func() {
		if stop != nil {
			stop()
		}
		cancel()
		screen.OnAction.Clear()
		e.RemoveNamedData(BindingKey(), screen)
		doc.Destroy()
		manager.Shutdown()
	})
	return nil
}

func (d UIDocumentEntityData) navigate(doc *document.Document, actions *hid.ActionMap) {
	if actions == nil {
		return
	}
	for _, b := range [...]struct{ action, key string }{
		{d.NextAction, "Tab"}, {d.PreviousAction, "Shift+Tab"}, {d.ConfirmAction, "Enter"}, {d.CancelAction, "Escape"},
	} {
		if b.action != "" && actions.Pressed(b.action) {
			doc.Navigate(b.key)
			return
		}
	}
}
