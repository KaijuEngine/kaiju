package ui_workspace

import (
	"encoding/json"
	"fmt"
	"slices"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/engine/ui/kui"
)

type studioParent struct {
	doc       *authoring.StudioDocument
	sample    string
	selection []string
}

func (w *UIWorkspace) validateComponentSave(child *authoring.StudioDocument) error {
	chain := make([]*authoring.StudioDocument, len(w.shell.parents)+1)
	chain[len(chain)-1] = child
	for i, p := range slices.Backward(w.shell.parents) {
		chain[i] = p.doc
		var data map[string]any
		if err := json.Unmarshal([]byte(p.sample), &data); err != nil {
			return err
		}
		if err := p.doc.ValidateComponent(w.project(), data, chain[i+1:]...); err != nil {
			return fmt.Errorf("Cannot save. %s requires a compatible component. %w", p.doc.Path(), err)
		}
	}
	return nil
}

func (w *UIWorkspace) activate(s *authoring.StudioDocument, sample string, keys []string) {
	w.restoreDocument(s, sample, keys)
	w.render()
}

// Generate once on open. Editing, undo and returning from a component must
// retain the artist's exact JSON, even if it is intentionally empty.
func (w *UIWorkspace) openSample(s *authoring.StudioDocument) (string, error) {
	data, err := automation.StudioSampleData(w.project(), s)
	if err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(data, "", "  ")
	return string(raw), err
}

func (w *UIWorkspace) restoreDocument(s *authoring.StudioDocument, sample string, keys []string) {
	w.stop()
	w.closeText()
	w.UiMan.Group.ClearFocus()
	w.shell.code = false
	w.docks()
	w.draft = s
	w.resetScenarios()
	w.designDocChanged()
	w.metrics, w.nodes = nil, nil
	w.texture = ""
	w.clearPreviewError()
	w.canvas.png = nil
	w.canvas.occurrence = ""
	w.frameCanvas()
	w.fitCanvas()
	w.source.SetTextWithoutEvent(s.Source())
	w.sample.SetTextWithoutEvent(sample)
	w.setInput("path", s.Path())
	w.element("frame").UI.Hide()
	if len(w.shell.parents) > 0 {
		w.display("back", "block")
	} else {
		w.display("back", "none")
	}
	w.selected = keys
	w.refreshStudio()
	if len(w.selected) == 0 {
		w.selectKeys(w.tree.Nodes[0].Key)
	}
}
func (w *UIWorkspace) enterComponent(id string) {
	if w.sc.pending {
		w.status(w.Host.Messages.Label("editor.studio.savePinnedScenariosBeforeOpeningA", "Save pinned scenarios before opening a component."))
		return
	}
	if w.busy() || w.playing {
		w.status(w.Host.Messages.Label("editor.studio.waitForADesignPreviewTo", "Wait for a design preview to inspect its component."))
		return
	}
	snap, err := w.StudioSnapshot()
	if err != nil {
		w.status(studioDiagnostic(w.Host.Messages, err.Error()))
		return
	}
	parent := snap.Document
	if err = parent.Check(w.project()); err != nil {
		w.status(studioDiagnostic(w.Host.Messages, err.Error()))
		return
	}
	doc, err := authoring.OpenStudio(w.project(), id)
	if err != nil {
		w.status(studioDiagnostic(w.Host.Messages, err.Error()))
		return
	}
	var sample string
	selected, instance := w.canvasPath(), ""
	for _, node := range w.nodes {
		if node.Source != "" || instance != "" && node.Path != selected {
			continue
		}
		n := w.node(node.Key)
		if n == nil || n.Tag != "use" || n.Attrs["src"] != id {
			continue
		}
		instance = node.Path
		if instance == selected {
			break
		}
	}
	if instance != "" {
		data, err := kui.InstanceData(parent.Source(), snap.Data, parent.Resolve, instance)
		if err != nil {
			w.status(studioDiagnostic(w.Host.Messages, err.Error()))
			return
		}
		raw, err := json.MarshalIndent(data, "", "  ")
		if err != nil {
			w.status(studioDiagnostic(w.Host.Messages, err.Error()))
			return
		}
		sample = string(raw)
	} else {
		sample, err = w.openSample(doc)
		if err != nil {
			w.previewError(studioDiagnostic(w.Host.Messages, err.Error()))
			return
		}
	}
	if _, err = parent.Resolve(id); err != nil {
		w.load(id)
		return
	}
	w.shell.parents = append(w.shell.parents, studioParent{parent, w.sample.Text(), slices.Clone(w.selected)})
	w.activate(doc, sample, nil)
}
func (w *UIWorkspace) leaveComponent() {
	depth := len(w.shell.parents)
	if depth == 0 {
		return
	}
	if w.unsaved() {
		w.status(w.Host.Messages.Label("editor.studio.saveOrUndoComponentEditsBefore", "Save or undo component edits before returning."))
		return
	}
	p := w.shell.parents[depth-1]
	parent, err := p.doc.WithComponent(w.project(), w.draft)
	w.shell.parents = w.shell.parents[:depth-1]
	if err != nil {
		// Return to the exact retained text and sample even when a file has
		// changed externally. Its original conflict checks still protect disk.
		w.restoreDocument(p.doc, p.sample, p.selection)
		w.shell.stale = true
		w.codeView(true)
		w.status(w.Host.Messages.Label("editor.studio.reportRecovered", "Recovered parent source. Copy unsaved edits before reopening.") + " " + studioDiagnostic(w.Host.Messages, err.Error()))
		return
	}
	w.activate(parent, p.sample, p.selection)
}
