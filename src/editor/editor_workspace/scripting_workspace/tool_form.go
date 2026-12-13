package scripting_workspace

import (
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/engine/ui/markup/document"
)

type toolForm struct {
	info session.ToolInfo
	keys []string
	rows []*document.Element
}

func (w *Workspace) Busy() bool { return w.recording != nil || w.cancel != nil }

func fieldHint(p session.Args) string {
	switch kind := p["type"]; kind {
	case "material":
		return "Material ID"
	case "int", "float":
		lo, hi := p["min"], p["max"]
		switch {
		case lo != nil && hi != nil:
			return fmt.Sprintf("%s (%v – %v)", kind, lo, hi)
		case lo != nil:
			return fmt.Sprintf("%s (min %v)", kind, lo)
		case hi != nil:
			return fmt.Sprintf("%s (max %v)", kind, hi)
		}
	}
	return fmt.Sprint(p["type"])
}

// LoadToolForm preserves the script draft underneath the form. Only Edit Lua
// replaces it with the invocation. Display extension data as plain text.
func (w *Workspace) LoadToolForm(info session.ToolInfo) {
	if w.Doc == nil {
		return
	}
	w.closeToolForm()
	w.code.Base().Hide()
	w.element("toolForm").UI.Show()
	w.element("toolTitle").InnerLabel().SetText(info.Label)
	keys := slices.Sorted(maps.Keys(info.Parameters))
	w.element("toolEmpty").UI.SetVisibility(len(keys) == 0)
	rows := w.Doc.DuplicateElementRepeat(w.element("toolField"), len(keys))
	for i, row := range rows {
		key := keys[i]
		p := info.Parameters[key]
		fields := row.Children
		fields[0].InnerLabel().SetText(key)
		fields[3].InnerLabel().SetText(fieldHint(p))
		if p["type"] == "bool" {
			fields[1].UI.Hide()
			fields[2].UI.ToCheckbox().SetCheckedWithoutEvent(p["default"] == true)
		} else {
			fields[2].UI.Hide()
			fields[1].UI.ToInput().SetTextWithoutEvent(fmt.Sprint(p["default"]))
		}
	}
	w.form = &toolForm{info, keys, rows}
	w.Doc.SetupInputTabIndexs()
	w.element("toolFields").UI.ToPanel().ResetScroll()
	w.variations, w.selected = nil, 0
	w.result.SetTextWithoutEvent("")
	w.status("Choose Preview or Run")
	w.controls()
}

func (w *Workspace) closeToolForm() {
	if w.form == nil {
		return
	}
	w.element("toolForm").UI.Hide()
	for _, row := range w.form.rows {
		w.Doc.RemoveElementWithoutApplyStyles(row)
	}
	w.form = nil
	w.Doc.SetupInputTabIndexs()
	w.code.Base().Show()
	w.controls()
}

// RefreshToolForm runs on the editor thread when installed tools change.
// Keep entered values across unrelated registrations.
func (w *Workspace) RefreshToolForm() {
	if w.form == nil {
		return
	}
	tools, ok := w.editor.(interface {
		LookupScriptTool(string) (session.ToolInfo, bool)
	})
	if !ok {
		return
	}
	info, ok := tools.LookupScriptTool(w.form.info.Name)
	if !ok {
		w.closeToolForm()
		w.status("Tool unavailable")
	} else if !reflect.DeepEqual(info, w.form.info) {
		w.LoadToolForm(info)
		w.status("Tool changed. Review parameters.")
	}
}

func fieldValue(kind any, text string) (any, error) {
	switch kind {
	case "int":
		n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("enter an integer")
		}
		return n, nil
	case "float":
		n, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return nil, fmt.Errorf("enter a finite number")
		}
		return n, nil
	default:
		return text, nil
	}
}

func (f *toolForm) invocation() (string, error) {
	values := session.Args{}
	for i, key := range f.keys {
		fields := f.rows[i].Children
		kind := f.info.Parameters[key]["type"]
		if kind == "bool" {
			values[key] = fields[2].UI.ToCheckbox().IsChecked()
			continue
		}
		v, err := fieldValue(kind, fields[1].UI.ToInput().Text())
		if err != nil {
			return "", fmt.Errorf("%s: %w", key, err)
		}
		values[key] = v
	}
	return f.info.Invocation(values)
}

func (w *Workspace) currentScript() (string, bool) {
	form := w.form
	if form == nil {
		return w.code.Text(), true
	}
	w.RefreshToolForm()
	if form != w.form {
		// A click on a stale form must never run the draft or new defaults.
		return "", false
	}
	script, err := form.invocation()
	if err != nil {
		w.status("Check parameters")
		w.result.SetTextWithoutEvent(err.Error())
		return "", false
	}
	return script, true
}
