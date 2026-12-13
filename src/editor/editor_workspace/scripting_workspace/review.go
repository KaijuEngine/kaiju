package scripting_workspace

import (
	"encoding/json"
	"fmt"
	"strings"
)

type variation struct {
	Name, Script, Version string
	Stage                 struct {
		Name  string
		Count int
	}
	Changes map[string][]string
}

func (v *variation) summary() string {
	var text strings.Builder
	fmt.Fprintf(&text, "Variation %q    Stage %q    Entities %d\n", v.Name, v.Stage.Name, v.Stage.Count)
	fmt.Fprintf(&text, "Added %d    Modified %d    Removed %d\n", len(v.Changes["added"]), len(v.Changes["modified"]), len(v.Changes["removed"]))
	for _, kind := range []string{"added", "modified", "removed"} {
		ids := v.Changes[kind]
		for _, id := range ids[:min(len(ids), 40)] {
			fmt.Fprintf(&text, "%s   %s\n", kind, id)
		}
		if len(ids) > 40 {
			fmt.Fprintf(&text, "... %d more %s\n", len(ids)-40, kind)
		}
	}
	text.WriteString("\nSource\n")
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
			w.status("Review failed")
			w.result.SetTextWithoutEvent(err.Error())
			return
		}
		if len(items) == 0 {
			w.status("No variations")
			w.result.SetTextWithoutEvent("Choose Preview to try the current script without applying its stage edits.")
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
	w.status(fmt.Sprintf("Variation %d / %d", index+1, len(w.variations)))
	w.result.SetTextWithoutEvent(w.variations[index].summary())
	w.result.SetScrollY(0)
	w.controls()
}

func (w *Workspace) resolve(accept bool) {
	if len(w.variations) == 0 {
		return
	}
	v := w.variations[w.selected]
	script, status := fmt.Sprintf("kaiju.history.discard(%q, %q)", v.Name, v.Version), "Discarded"
	if accept {
		script, status = fmt.Sprintf("kaiju.history.accept(%q, nil, %q)", v.Name, v.Version), "Accepted"
	}
	w.execute(script, func(any) {
		w.status(status)
		w.result.SetTextWithoutEvent(fmt.Sprintf("%s %q. Choose Review to inspect remaining variations.", status, v.Name))
	})
}
