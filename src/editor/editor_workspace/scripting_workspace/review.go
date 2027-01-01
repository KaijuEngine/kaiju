package scripting_workspace

import (
	"encoding/json"
	"fmt"
	"strings"

	"kaijuengine.com/localization"
)

type variation struct {
	Name, Script, Version string
	Stage                 struct {
		Name  string
		Count int
	}
	Changes map[string][]string
}

func (v *variation) summary(m *localization.Messages) string {
	var text strings.Builder
	fmt.Fprintf(&text, "%s %q    Stage %q    %s %d\n", m.Label("editor.studio.infoVariation", "Variation"), v.Name, v.Stage.Name, m.Label("editor.studio.infoEntities", "Entities"), v.Stage.Count)
	labels := map[string]string{"added": m.Label("editor.studio.infoAdded", "Added"), "modified": m.Label("editor.studio.infoModified", "Modified"), "removed": m.Label("editor.studio.infoRemoved", "Removed")}
	fmt.Fprintf(&text, "%s %d    %s %d    %s %d\n", labels["added"], len(v.Changes["added"]), labels["modified"], len(v.Changes["modified"]), labels["removed"], len(v.Changes["removed"]))
	for _, kind := range []string{"added", "modified", "removed"} {
		ids := v.Changes[kind]
		label := labels[kind]
		for _, id := range ids[:min(len(ids), 40)] {
			fmt.Fprintf(&text, "%s   %s\n", label, id)
		}
		if len(ids) > 40 {
			text.WriteString(m.Format("editor.studio.infoTotalMoreKind", localization.Args{"total": len(ids) - 40, "kind": label}) + "\n")
		}
	}
	text.WriteString("\n" + m.Label("editor.studio.source", "Source") + "\n")
	text.WriteString(v.Script)
	return text.String()
}

// Keep the draft untouched. Display remote source as text only. Accepting
// a variation merges its stored document without executing that source again.
func (w *Workspace) review(prefer string) {
	w.execute("return kaiju.history.list()", func(result any) {
		data, _ := result.(map[string]any)
		b, err := json.Marshal(data["value"])
		var items []variation
		if err == nil {
			err = json.Unmarshal(b, &items)
		}
		if err != nil {
			w.status(w.Host.Messages.Label("editor.studio.reviewFailed", "Review failed"))
			w.result.SetTextWithoutEvent(err.Error())
			return
		}
		if len(items) == 0 {
			w.status(w.Host.Messages.Label("editor.studio.noVariations", "No variations"))
			w.result.SetTextWithoutEvent(w.Host.Messages.Label("editor.studio.choosePreviewToTryTheCurrent", "Choose Preview to try the current script without applying its stage edits."))
			return
		}
		w.variations = items
		index := 0
		for i, item := range items {
			if item.Name == prefer {
				index = i
				break
			}
		}
		w.showVariation(index)
	})
}

func (w *Workspace) showVariation(index int) {
	if index < 0 || index >= len(w.variations) {
		return
	}
	w.selected = index
	w.status(fmt.Sprintf("%s %d / %d", w.Host.Messages.Label("editor.studio.infoVariation", "Variation"), index+1, len(w.variations)))
	w.result.SetTextWithoutEvent(w.variations[index].summary(w.Host.Messages))
	w.result.SetScrollY(0)
	w.controls()
}

func (w *Workspace) resolve(accept bool) {
	if len(w.variations) == 0 {
		return
	}
	v := w.variations[w.selected]
	script, status := fmt.Sprintf("kaiju.history.discard(%q, %q)", v.Name, v.Version), w.Host.Messages.Label("editor.studio.infoDiscarded", "Discarded")
	if accept {
		script, status = fmt.Sprintf("kaiju.history.accept(%q, nil, %q)", v.Name, v.Version), w.Host.Messages.Label("editor.studio.infoAccepted", "Accepted")
	}
	w.execute(script, func(any) {
		w.status(status)
		w.result.SetTextWithoutEvent(fmt.Sprintf("%s %q. %s", status, v.Name, w.Host.Messages.Label("editor.studio.infoChooseReviewToInspectRemainingVariations", "Choose Review to inspect remaining variations.")))
	})
}
