package motion_workspace

import (
	"encoding/json"
	"strings"
	"unicode/utf8"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// Format the same structured changes as motion.current. The native text
// area recycles rows and supports copying even with editing disabled.
func (w *Workspace) changeLines(changes []fields) (string, map[int][]ui.TextColorSpan) {
	var text strings.Builder
	spans := map[int][]ui.TextColorSpan{}
	line := 0
	write := func(s string, color matrix.Color) {
		spans[line] = []ui.TextColorSpan{{End: utf8.RuneCountInString(s), FG: color}}
		text.WriteString(s)
		text.WriteByte('\n')
		line++
	}
	for _, change := range changes {
		label := w.motionLabel(str(change["kind"]))
		if id := str(change["id"]); id != "" {
			label += "   /   " + id
		}
		write(label+"   /   "+w.motionLabel(str(change["field"])), matrix.Color{.62, .84, 1, 1})
		if value := change["before"]; value != nil {
			raw, _ := json.Marshal(value)
			write("  -  "+string(raw), matrix.Color{1, .63, .63, 1})
		}
		if value := change["after"]; value != nil {
			raw, _ := json.Marshal(value)
			write("  +  "+string(raw), matrix.Color{.46, .9, .77, 1})
		}
		text.WriteByte('\n')
		line++
	}
	return text.String(), spans
}

func (w *Workspace) showChanges() error {
	if w.viewingChanges {
		return nil
	}
	if w.Doc != nil {
		left, err := w.draft.Source()
		if err != nil {
			return err
		}
		right, err := w.proposal.Source()
		if err != nil {
			return err
		}
		changes := proposalChanges(left, right)
		w.label("moChangesTitle", w.messages().FormatLabel("editor.animUI.changes", "Changed fields   /   {count}      -  Current      +  Proposed", localization.Args{"count": len(changes)}))
		text, spans := w.changeLines(changes)
		area := w.el("moChangesText").UI.ToTextArea()
		area.SetReadOnly(true)
		area.SetWrap(true)
		area.SetTextWithoutEvent(text)
		area.SetLineSpansBulk(spans)
		area.SetScrollY(0)
	}
	w.pause()
	w.viewingChanges = true
	w.refresh()
	return nil
}

func (w *Workspace) closeChanges() {
	if !w.viewingChanges {
		return
	}
	if w.Doc != nil {
		area := w.el("moChangesText").UI.ToTextArea()
		area.RemoveFocus()
		area.ClearColorRanges()
		area.SetTextWithoutEvent("")
	}
	w.viewingChanges = false
	w.refresh()
}
