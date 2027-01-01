package animation_workspace

import (
	"fmt"
	"strings"

	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/localization"
)

// Keep text layout bounded even when the clock returns tens of thousands
// of events. Page changes reuse the existing trace without resampling.
const tracePageSize = 32

func traceEndpoint(label, value string) (*float64, error) {
	if value == "" {
		return nil, nil
	}
	n, err := animParse(value)
	if err != nil {
		return nil, &displayError{fmt.Errorf("%s needs a finite time in seconds", label), func(w *Workspace) string {
			return w.messages().FormatLabel("editor.animUI.error.FieldNeedsAFiniteTimeInSeconds", "{field} needs a finite time in seconds", localization.Args{"field": w.inputCaption(label)})
		}}
	}
	return &n, nil
}

func readCueTrace(m *animationdoc.Document, from, to, mode string, start, reverse bool) (animationdoc.CueTrace, error) {
	a, err := traceEndpoint("From", from)
	if err != nil {
		return animationdoc.CueTrace{}, err
	}
	b, err := traceEndpoint("To", to)
	if err != nil {
		return animationdoc.CueTrace{}, err
	}
	if reverse {
		first, last := 0.0, m.Clip().Duration
		if a == nil {
			a = &first
		}
		if b == nil {
			b = &last
		}
		a, b = b, a
		start = start && *a == 0
	}
	return m.Trace(a, b, mode, start)
}

func (w *Workspace) traceCues(reverse bool) {
	start := w.el("traceStart").UI.ToCheckbox()
	trace, err := readCueTrace(w.model, w.inputText("traceFrom"), w.inputText("traceTo"),
		w.el("traceMode").UI.ToSelect().Value(), start.IsChecked(), reverse)
	if err != nil {
		w.closeReview()
		w.fail(err)
		return
	}
	if reverse {
		w.setInput("traceFrom", animNumber(trace.From))
		w.setInput("traceTo", animNumber(trace.To))
		start.SetCheckedWithoutEvent(trace.Start)
	}
	w.reviewDetails(w.messages().Label("editor.animUI.cueTrace", "Cue trace")+" · "+w.model.Clip().Name, w.traceDetails(trace, 0))
	w.review.trace = trace
	if len(trace.Events) > tracePageSize {
		w.Doc.SetElementClasses(w.el("tracePages"), "row")
		w.showTracePage(0)
	}
}

func (w *Workspace) showTracePage(page int) {
	trace := w.review.trace
	count := (len(trace.Events) + tracePageSize - 1) / tracePageSize
	if page < 0 || page >= count {
		return
	}
	w.review.tracePage = page
	w.el("tracePrev").UI.SetDisabled(page == 0)
	w.el("traceNext").UI.SetDisabled(page == count-1)
	w.el("tracePageLabel").InnerLabel().SetText(w.messages().FormatLabel("editor.animUI.page", "Page {page} of {count}", localization.Args{"page": page + 1, "count": count}))
	w.el("reviewBody").InnerLabel().SetText(w.traceDetails(trace, page))
	w.el("reviewWindow").UIPanel.SetScrollY(0)
}

func (w *Workspace) traceDetails(t animationdoc.CueTrace, page int) string {
	var b strings.Builder
	mode := t.Mode
	switch mode {
	case "pingpong":
		mode = w.messages().Label("editor.animUI.tracePing", "ping-pong")
	case "once":
		mode = w.messages().Label("editor.animUI.traceOnce", "once")
	case "loop":
		mode = w.messages().Label("editor.animUI.traceLoop", "loop")
	}
	b.WriteString(w.messages().FormatLabel("editor.animUI.interval", "{mode} · {from} s to {to} s", localization.Args{"mode": mode, "from": fmt.Sprintf("%g", t.From), "to": fmt.Sprintf("%g", t.To)}))
	if t.To < t.From {
		b.WriteString(" · " + w.messages().Label("editor.animUI.reverse", "reverse"))
	}
	if t.Start {
		b.WriteString(" · " + w.messages().Label("editor.animUI.inclStart", "including start"))
	}
	if len(t.Events) == 0 {
		b.WriteString("\n\n" + w.messages().Label("editor.animUI.noCues", "No cues fire in this interval."))
		if t.To < t.From {
			b.WriteString(" " + w.messages().Label("editor.animUI.reverseCues", "Only cues with Reverse enabled fire when the clip travels backward."))
		}
		return b.String()
	}
	first := page * tracePageSize
	last := min(first+tracePageSize, len(t.Events))
	b.WriteString(" · " + w.messages().FormatLabel("editor.animUI.events", "Events {first}–{last} of {count}", localization.Args{"first": first + 1, "last": last, "count": len(t.Events)}) + "\n\n" + w.messages().Label("editor.animUI.eventColumns", "Elapsed (s)     Clip (s)     Cue index     Target  /  Component  /  Event"))
	for _, e := range t.Events[first:last] {
		target := e.Target
		if target == "" {
			target = w.messages().Label("editor.animUI.traceSelf", "self")
		}
		fmt.Fprintf(&b, "\n%g     %g     #%d     %s  /  %s  /  %s", e.Elapsed, e.Time, e.Index, target, e.Component, e.Event)
	}
	return b.String()
}
