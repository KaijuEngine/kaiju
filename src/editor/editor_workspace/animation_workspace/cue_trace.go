package animation_workspace

import (
	"fmt"
	"strings"

	"kaijuengine.com/editor/authoring/animationdoc"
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
		return nil, fmt.Errorf("%s needs a finite time in seconds", label)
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
	w.reviewDetails("Cue trace · "+w.model.Clip().Name, traceDetails(trace, 0))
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
	w.el("tracePageLabel").InnerLabel().SetText(fmt.Sprintf("Page %d of %d", page+1, count))
	w.el("reviewBody").InnerLabel().SetText(traceDetails(trace, page))
	w.el("reviewWindow").UIPanel.SetScrollY(0)
}

func traceDetails(t animationdoc.CueTrace, page int) string {
	var b strings.Builder
	mode := t.Mode
	if mode == "pingpong" {
		mode = "ping-pong"
	}
	fmt.Fprintf(&b, "%s · %g s to %g s", mode, t.From, t.To)
	if t.To < t.From {
		b.WriteString(" · reverse")
	}
	if t.Start {
		b.WriteString(" · including start")
	}
	if len(t.Events) == 0 {
		b.WriteString("\n\nNo cues fire in this interval.")
		if t.To < t.From {
			b.WriteString(" Only cues with Reverse enabled fire when the clip travels backward.")
		}
		return b.String()
	}
	first := page * tracePageSize
	last := min(first+tracePageSize, len(t.Events))
	fmt.Fprintf(&b, " · Events %d–%d of %d\n\nElapsed (s)     Clip (s)     Cue index     Target  /  Component  /  Event", first+1, last, len(t.Events))
	for _, e := range t.Events[first:last] {
		target := e.Target
		if target == "" {
			target = "self"
		}
		fmt.Fprintf(&b, "\n%g     %g     #%d     %s  /  %s  /  %s", e.Elapsed, e.Time, e.Index, target, e.Component, e.Event)
	}
	return b.String()
}
