/******************************************************************************/
/* reference_viewer_overlay.go                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package reference_viewer

import (
	"fmt"
	"log/slog"
	"strings"

	"kaijuengine.com/editor/editor_overlay"

	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/profiler/tracing"
)

var existing *ReferenceViewer

type ReferenceViewer struct {
	doc           *document.Document
	entryTemplate *document.Element
	uiMan         ui.Manager
	OnClose       events.Event
	OnNavigate    func(root, ref project.ContentReference)
	unbind        func()
	lines         []string
	host          *engine.Host
}

func Show(host *engine.Host, p *project.Project, id string) (*ReferenceViewer, error) {
	defer tracing.NewRegion("reference_viewer.Show").End()
	// Only allow one reference viewer open at a time.
	if existing != nil {
		existing.Close()
	}
	referenceViewer := &ReferenceViewer{host: host}
	referenceViewer.uiMan.Init(host)
	var err error
	referenceViewer.doc, err = markup.DocumentFromHTMLAsset(&referenceViewer.uiMan, "editor/ui/overlay/reference_viewer.go.html",
		nil, map[string]func(*document.Element){
			"clickMiss": referenceViewer.clickMiss,
			"copyReferences": func(*document.Element) {
				if len(referenceViewer.lines) > 0 {
					host.Window.CopyToClipboard(strings.Join(referenceViewer.lines, "\n"))
				}
			},
		})
	if err != nil {
		referenceViewer.uiMan.Shutdown()
		return nil, err
	}
	referenceViewer.entryTemplate, _ = referenceViewer.doc.GetElementById("entryTemplate")
	status, _ := referenceViewer.doc.GetElementById("status")
	existing = referenceViewer
	referenceViewer.unbind = editor_overlay.OnEscape(host, referenceViewer.Close)
	go func() {
		count := 0
		err := p.FindReferencesWithCallback(id, func(ref project.ContentReference) {
			count++
			referenceViewer.onFound(ref)
		})
		if err != nil {
			slog.Error("failed to find all references for content", "error", err)
		}
		host.RunOnMainThread(func() {
			if referenceViewer != existing {
				return
			}
			switch {
			case err != nil:
				status.InnerLabel().SetText(host.Messages.Label("editor.dialog.referenceFailure", "Could not finish searching for references."))
			case count == 0:
				status.InnerLabel().SetText(host.Messages.Label("editor.dialog.noReferences", "No references found."))
			default:
				status.UI.Hide()
				label, _ := referenceViewer.doc.GetElementById("resultCount")
				text := fmt.Sprintf("%d sources", count)
				if host.Messages != nil {
					text = host.Messages.Plural("editor.dialog.sources", count, nil)
				} else if count == 1 {
					text = "1 source"
				}
				label.InnerLabel().SetText(text)
			}
		})
	}()

	return referenceViewer, nil
}

func (o *ReferenceViewer) onFound(newRef project.ContentReference) {
	o.host.RunOnMainThread(func() {
		if o != existing {
			return
		}
		var nest func(parent *document.Element, ref project.ContentReference, depth int)
		nest = func(parent *document.Element, ref project.ContentReference, depth int) {
			e := o.doc.DuplicateElementToParent(o.entryTemplate, parent)
			row := e.Children[0]
			row.Children[0].InnerLabel().SetText(ref.Name)
			row.Children[1].InnerLabel().SetText(ref.Source)
			o.lines = append(o.lines, strings.Repeat("  ", depth)+ref.Name+" · "+ref.Source+" · "+ref.Id)
			row.Children[2].UI.AddEvent(ui.EventTypeClick, func() { o.host.Window.CopyToClipboard(ref.Id) })
			row.Children[3].UI.SetVisibility(o.OnNavigate != nil)
			row.Children[3].UI.AddEvent(ui.EventTypeClick, func() {
				if o.OnNavigate != nil && existing == o {
					o.Close()
					o.OnNavigate(newRef, ref)
				}
			})
			if depth > 0 {
				o.doc.SetElementClassesWithoutApply(e, "entry", "entryChild")
			}
			for _, child := range ref.SubReference {
				nest(e, child, depth+1)
			}
		}
		nest(o.entryTemplate.Parent.Value(), newRef, 0)
		o.doc.ApplyStyles()
	})
}

func (o *ReferenceViewer) Close() {
	defer tracing.NewRegion("ReferenceViewer.Close").End()
	if existing != o {
		return
	}
	existing = nil
	o.unbind()
	o.doc.Destroy()
	o.host.RunNextFrame(o.uiMan.Shutdown)
	o.OnClose.Execute()
}

func (o *ReferenceViewer) clickMiss(*document.Element) {
	defer tracing.NewRegion("ReferenceViewer.clickMiss").End()
	o.Close()
}
