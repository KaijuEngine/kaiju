package scripting_workspace

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
)

type toolForm struct {
	info session.ToolInfo
	keys []string
	rows []*document.Element
}

func (w *Workspace) Busy() bool { return w.recording != nil || w.cancel != nil }

func fieldHint(m *localization.Messages, p session.Args) string {
	switch kind := p["type"]; kind {
	case "material":
		return m.Label("editor.studio.reportMaterial", "Material ID")
	case "int", "float":
		lo, hi := p["min"], p["max"]
		switch {
		case lo != nil && hi != nil:
			return fmt.Sprintf("%s (%v – %v)", kind, lo, hi)
		case lo != nil:
			return m.FormatLabel("editor.studio.reportMinimum", "{type} (min {value})", localization.Args{"type": kind, "value": lo})
		case hi != nil:
			return m.FormatLabel("editor.studio.reportMaximum", "{type} (max {value})", localization.Args{"type": kind, "value": hi})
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
		fields[3].InnerLabel().SetText(fieldHint(w.Host.Messages, p))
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
	w.status(w.Host.Messages.Label("editor.studio.choosePreviewOrRun", "Choose Preview or Run"))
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
		w.status(w.Host.Messages.Label("editor.studio.toolUnavailable", "Tool unavailable"))
	} else if !reflect.DeepEqual(info, w.form.info) {
		w.LoadToolForm(info)
		w.status(w.Host.Messages.Label("editor.studio.toolChangedReviewParameters", "Tool changed. Review parameters."))
	}
}

func (f *toolForm) invocation(m *localization.Messages) (string, error) {
	values := session.Args{}
	for i, key := range f.keys {
		fields := f.rows[i].Children
		kind := f.info.Parameters[key]["type"]
		if kind == "bool" {
			values[key] = fields[2].UI.ToCheckbox().IsChecked()
			continue
		}
		v, err := session.ToolFieldValue(kind, fields[1].UI.ToInput().Text())
		if err != nil {
			if kind == "int" {
				return "", errors.New(m.FormatLabel("editor.studio.reportInteger", "{field}: enter an integer", localization.Args{"field": key}))
			}
			return "", errors.New(m.FormatLabel("editor.studio.reportFinite", "{field}: enter a finite number", localization.Args{"field": key}))
		}
		values[key] = v
	}
	script, err := f.info.Invocation(values)
	if err != nil {
		return "", toolParameterError(m, err)
	}
	return script, nil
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
	script, err := form.invocation(w.Host.Messages)
	if err != nil {
		w.status(w.Host.Messages.Label("editor.studio.checkParameters", "Check parameters"))
		w.result.SetTextWithoutEvent(err.Error())
		return "", false
	}
	return script, true
}

func toolParameterError(m *localization.Messages, err error) error {
	if name, ok := strings.CutPrefix(err.Error(), "invalid value or range for parameter "); ok {
		return errors.New(m.FormatLabel("editor.studio.reportInvalidParameter", "Invalid value or range for parameter {name}", localization.Args{"name": name}))
	}
	if name, ok := strings.CutPrefix(err.Error(), "unknown parameter "); ok {
		return errors.New(m.FormatLabel("editor.studio.reportUnknownParameter", "Unknown parameter {name}", localization.Args{"name": name}))
	}
	return err
}
