package animation_workspace

import (
	"fmt"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/sequence"
	"kaijuengine.com/engine/ui/kui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	stageui "kaijuengine.com/engine_entity_data/engine_entity_data_ui"
	"kaijuengine.com/matrix"
)

type screenPreview struct {
	compiled     *kui.Result
	doc          *document.Document
	presentation *kui.Presentation
}
type screenPreviews map[*editor_stage_manager.StageEntity]*screenPreview

func (w *Workspace) screen(e *editor_stage_manager.StageEntity) (*kui.Result, error) {
	// Read the live component directly. A whole Stage snapshot would end
	// the current preview when the user opens the property picker.
	for _, b := range e.DataBindings() {
		if b.Gen.RegisterKey != stageui.BindingKey() || b.BoundData == nil {
			continue
		}
		binding := stages.EntityDataBinding{
			RegistraionKey: b.Gen.RegisterKey, Version: b.Version,
			Fields: make(map[string]any, len(b.Fields)),
		}
		for _, field := range b.Fields {
			binding.Fields[field.Name] = b.FieldValue(field.Idx)
		}
		d := &authoring.Document{Files: w.ed.ProjectFileSystem(), Cache: w.ed.Cache()}
		return d.Presentation(binding)
	}
	return nil, fmt.Errorf("no UI document on %s", e.Name())
}

func (w *Workspace) uiProperties(e *editor_stage_manager.StageEntity) []string {
	if c, err := w.screen(e); err == nil {
		return authoring.PresentationProperties(c)
	}
	return nil
}

func (screens screenPreviews) bind(w *Workspace, e *editor_stage_manager.StageEntity, prop string) (func(any) error, error) {
	s := screens[e]
	if s == nil {
		c, err := w.screen(e)
		if err != nil {
			return nil, err
		}
		s = &screenPreview{compiled: c}
		screens[e] = s
	}
	id, key := sequence.UI(prop)
	return func(value any) error {
		if s.doc == nil {
			handlers := map[string]func(*document.Element){}
			for _, name := range s.compiled.Actions {
				handlers[name] = func(*document.Element) {}
			}
			const previewCSS = "body { position:absolute; width:100%; height:100%; overflow:hidden; pointer-events:none; }"
			s.doc = markup.DocumentFromHTMLStringStandard(&w.UiMan, s.compiled.HTML, previewCSS, "", nil, handlers, w.el("view"))
			s.presentation = kui.NewPresentation(s.doc)
		}
		return s.presentation.ApplyPresentation(id, key, matrix.Float(value.(float64)))
	}, nil
}

func (screens screenPreviews) seek(seconds float64) {
	for _, s := range screens {
		s.doc.SeekAnimations(seconds)
	}
}

func (screens screenPreviews) destroy() {
	for _, s := range screens {
		if s.doc != nil {
			s.doc.Destroy()
		}
	}
	clear(screens)
}
