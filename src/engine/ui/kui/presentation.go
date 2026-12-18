package kui

import (
	"fmt"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
)

// Presentation samples a loaded screen by HTML ID. No timers, page changes,
// relationship state or story rules are owned by this adapter.
type Presentation struct {
	doc     *document.Document
	targets map[string]*presentationTarget
}

type presentationTarget struct {
	panel     *ui.Panel
	reveal    *ui.TextReveal
	frames    []*ui.Panel
	last      matrix.Float
	completed bool
	fade      bool
}

func NewPresentation(doc *document.Document) *Presentation {
	return &Presentation{doc: doc, targets: make(map[string]*presentationTarget)}
}

func (p *Presentation) target(id, property string) (*presentationTarget, error) {
	t := p.targets[id]
	if t != nil && (property == "opacity" || property == "reveal" && t.reveal != nil || property == "portrait" && t.frames != nil) {
		return t, nil
	}
	e, ok := p.doc.GetElementById(id)
	if !ok || e.UIPanel == nil {
		return nil, fmt.Errorf("missing presentation element with id %q", id)
	}
	if t == nil {
		t = &presentationTarget{panel: e.UIPanel}
	}
	switch property {
	case "reveal":
		var labels []*ui.Label
		var walk func(*document.Element)
		walk = func(node *document.Element) {
			if node.UI != nil && node.UI.IsType(ui.ElementTypeLabel) {
				labels = append(labels, node.UI.ToLabel())
				return
			}
			for _, child := range node.Children {
				walk(child)
			}
		}
		walk(e)
		if len(labels) == 0 {
			return nil, fmt.Errorf("element %q has no text to reveal", id)
		}
		t.reveal = ui.NewTextReveal(labels...)
	case "portrait":
		var frames []*ui.Panel
		for _, child := range e.Children {
			if child.UI != nil && !child.UI.IsType(ui.ElementTypeLabel) && child.UIPanel != nil {
				frames = append(frames, child.UIPanel)
			}
		}
		if len(frames) < 2 {
			return nil, fmt.Errorf("portrait %q requires at least two element children", id)
		}
		t.frames = frames
	case "opacity":
		t.fade = true
	default:
		return nil, fmt.Errorf("unknown presentation property %q", property)
	}
	p.targets[id] = t
	return t, nil
}

// ApplyPresentation samples a normalized track. Portrait frames are direct
// children in document order. Any number of image and text layers can live
// inside a frame. Opacity is independent, so fades can overlap frame changes.
func (p *Presentation) ApplyPresentation(id, property string, progress matrix.Float) error {
	if !(progress >= 0 && progress <= 1) {
		return fmt.Errorf("presentation progress %g outside [0,1]", progress)
	}
	t, err := p.target(id, property)
	if err != nil {
		return err
	}
	switch property {
	case "reveal":
		if progress < t.last {
			t.completed = false
		}
		t.last = progress
		if !t.completed {
			t.reveal.Show(int(progress * matrix.Float(t.reveal.Len())))
		}
	case "portrait":
		index := min(int(progress*matrix.Float(len(t.frames))), len(t.frames)-1)
		for i, f := range t.frames {
			f.SetFrameVisible(i == index)
		}
	case "opacity":
		t.fade = true
		t.panel.SetPresentationOpacity(progress)
	}
	return nil
}

// Complete instantly exposes a line for the rest of this forward playback.
// A backward seek (including replay) releases the override.
func (p *Presentation) Complete(id string) error {
	t, err := p.target(id, "reveal")
	if err != nil {
		return err
	}
	t.completed = true
	t.reveal.Complete()
	return nil
}

// Restore releases only the presentation's paint overrides. CSS, localized
// data, keyboard focus and subsequent layout updates remain intact.
func (p *Presentation) Restore() {
	for _, t := range p.targets {
		if t.reveal != nil {
			t.reveal.Complete()
		}
		if t.fade {
			t.panel.SetPresentationOpacity(1)
		}
		for _, f := range t.frames {
			f.SetFrameVisible(true)
		}
	}
	clear(p.targets)
}
