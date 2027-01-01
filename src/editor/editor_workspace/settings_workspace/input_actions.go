package settings_workspace

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

// Fields stay as text until Save so incomplete numbers survive switching
// actions, switching workspaces and rebuilding the settings document.
type inputEditor struct {
	saved           hid.ActionConfig
	actions         []actionFields
	action, binding int
	revision        string
	dirty           bool
}

type actionFields struct {
	name, delay, interval string
	bindings              []bindingFields
}

type bindingFields struct {
	momentum                                 bool
	source, control, device, scale, deadzone string
}

func (b bindingFields) sourceLabel(m *localization.Messages) string {
	switch b.source {
	case "Key":
		return m.Label("editor.settings.key", "Key")
	case "Gesture":
		return m.Label("editor.settings.gesture", "Gesture")
	case "Button":
		return m.Label("editor.settings.button", "Button")
	case "Axis":
		return m.Label("editor.settings.axis", "Axis")
	}
	return b.source
}

func (b bindingFields) label(m *localization.Messages) string {
	name := b.sourceLabel(m) + "   /   " + b.control
	if b.source == "Button" || b.source == "Axis" {
		name += "   (#" + b.device + ")"
	}
	return name
}

func inputFields(config hid.ActionConfig, revision string) inputEditor {
	d := inputEditor{revision: revision, saved: config}
	for _, a := range config {
		row := actionFields{name: a.Name, delay: fmt.Sprint(a.RepeatDelay), interval: fmt.Sprint(a.RepeatInterval)}
		for _, b := range a.Bindings {
			item := bindingFields{source: "Key", control: b.Key, device: strconv.Itoa(b.Device), scale: fmt.Sprint(b.Scale), deadzone: fmt.Sprint(b.Deadzone)}
			if b.Gesture != "" {
				item.source, item.control, item.momentum = "Gesture", b.Gesture, b.Momentum
			} else if b.Button != "" {
				item.source, item.control = "Button", b.Button
			} else if b.Axis != "" {
				item.source, item.control = "Axis", b.Axis
			}
			row.bindings = append(row.bindings, item)
		}
		d.actions = append(d.actions, row)
	}
	return d
}

func (d *inputEditor) config() (hid.ActionConfig, error) {
	return d.localizedConfig(nil)
}

func (d *inputEditor) localizedConfig(m *localization.Messages) (hid.ActionConfig, error) {
	cfg := make(hid.ActionConfig, len(d.actions))
	for i, row := range d.actions {
		a := &cfg[i]
		a.Name = row.name
		var problem error
		number := func(label, raw string) matrix.Float {
			n, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
			if err != nil && problem == nil {
				problem = errors.New(m.FormatLabel("editor.settings.needNum", "Action {index} ({name}) needs a number for {field}.", localization.Args{"index": i + 1, "name": row.name, "field": label}))
			}
			return matrix.Float(n)
		}
		a.RepeatDelay = number(m.Label("editor.settings.delay", "Repeat delay (s)"), row.delay)
		a.RepeatInterval = number(m.Label("editor.settings.interval", "Repeat interval (s)"), row.interval)
		for j, item := range row.bindings {
			b := hid.Binding{Scale: number(m.Label("editor.scale", "Scale"), item.scale)}
			switch item.source {
			case "Gesture":
				b.Gesture, b.Momentum = item.control, item.momentum
			case "Key":
				b.Key = item.control
			case "Button":
				b.Button = item.control
			case "Axis":
				b.Axis = item.control
				b.Deadzone = number(m.Label("editor.settings.deadzone", "Deadzone"), item.deadzone)
			}
			if item.source == "Button" || item.source == "Axis" {
				device, err := strconv.Atoi(strings.TrimSpace(item.device))
				if err != nil {
					return nil, errors.New(m.FormatLabel("editor.settings.needPad", "Action {index}, binding {binding} needs a whole number for the gamepad.", localization.Args{"index": i + 1, "binding": j + 1}))
				}
				b.Device = device
			}
			a.Bindings = append(a.Bindings, b)
		}
		if problem != nil {
			return nil, problem
		}
	}
	return cfg, inputDiagnostic(m, cfg.Validate())
}

func (w *SettingsWorkspace) inputStatus(msg string) {
	w.element("inputStatus").InnerLabel().SetText(msg)
}

func (w *SettingsWorkspace) loadInputMap(discard bool) {
	if w.inputs.dirty && !discard {
		return
	}
	config, rev, err := pfs.ReadInputActions(w.editor.ProjectFileSystem())
	if err != nil {
		w.inputStatus(err.Error())
		w.element("saveInputMap").UI.SetDisabled(true)
		w.element("newInputAction").UI.SetDisabled(true)
		w.element("actionForm").UI.Hide()
		return
	}
	w.inputs = inputFields(config, rev)
	w.element("saveInputMap").UI.SetDisabled(false)
	w.element("newInputAction").UI.SetDisabled(false)
	w.showInputMap()
}

func (w *SettingsWorkspace) showInputMap() {
	d := &w.inputs
	if d.dirty {
		w.inputStatus(w.messages().Label("editor.settings.unsaved", "Unsaved changes. Save to apply on the next game build."))
	} else {
		w.inputStatus(pfs.InputActionsPath)
	}
	w.element("actionForm").UI.SetVisibility(len(d.actions) > 0)
	w.element("emptyInputMap").UI.SetVisibility(len(d.actions) == 0)
	if len(d.actions) == 0 {
		return
	}

	actions := w.element("gameActions").UI.ToSelect()
	actions.ClearOptions()
	for i, a := range d.actions {
		actions.AddOption(a.name, strconv.Itoa(i))
	}
	actions.PickOptionWithoutEvent(d.action)
	a := d.actions[d.action]
	set := func(id, value string) { w.element(id).UI.ToInput().SetTextWithoutEvent(value) }
	set("gameActionName", a.name)
	set("repeatDelay", a.delay)
	set("repeatInterval", a.interval)
	bindings := w.element("gameBindings").UI.ToSelect()
	bindings.ClearOptions()
	for i, b := range a.bindings {
		bindings.AddOption(b.label(w.messages()), strconv.Itoa(i))
	}
	w.element("bindingForm").UI.SetVisibility(len(a.bindings) > 0)
	w.element("removeBinding").UI.SetDisabled(len(a.bindings) == 0)
	if len(a.bindings) == 0 {
		return
	}
	bindings.PickOptionWithoutEvent(d.binding)
	b := a.bindings[d.binding]
	w.element("controlLabel").InnerLabel().SetText(b.sourceLabel(w.messages()))
	picker := w.element("bindingControl")
	controls := picker.UI.ToSelect()
	// Reuse the native option widgets while browsing bindings of the same kind.
	if picker.Attribute("data-source") != b.source {
		picker.SetAttribute("data-source", b.source)
		controls.ClearOptions()
		var options []string
		row := w.element("bindingControlRow")
		switch b.source {
		case "Gesture":
			options = hid.GestureControls()
			row.SetAttribute("title", w.messages().Label("editor.settings.gestureHelp", "Use a touchpad gesture when available. Add a keyboard or controller alternative for devices that lack it."))
		case "Button":
			options = hid.ButtonNames()
			row.SetAttribute("title", w.messages().Label("editor.settings.buttonHelp", "Chooses the button on the selected gamepad. Holding it contributes the binding’s scale to the action."))
		case "Axis":
			options = hid.AxisNames()
			row.SetAttribute("title", w.messages().Label("editor.settings.axisHelp", "Chooses the stick axis or trigger on the selected gamepad. Deadzone and scale adjust its analog value."))
		default:
			options = hid.KeyboardNames()
			row.SetAttribute("title", w.messages().Label("editor.settings.keyHelp", "Chooses the keyboard key for this binding. Holding it contributes the binding’s scale to the action."))
		}
		for _, name := range options {
			controls.AddOption(name, name)
		}
	}
	controls.PickOptionByLabelWithoutEvent(strings.ToLower(strings.TrimSpace(b.control)))
	w.element("padRow").UI.SetVisibility(b.source == "Button" || b.source == "Axis")
	w.element("momentumRow").UI.SetVisibility(b.source == "Gesture" && !strings.HasPrefix(b.control, "swipe_"))
	momentum := w.element("bindingMomentum").UI.ToSelect()
	momentum.PickOptionWithoutEvent(0)
	if b.momentum {
		momentum.PickOptionWithoutEvent(1)
	}
	w.element("deadzoneRow").UI.SetVisibility(b.source == "Axis")
	set("gamepadDevice", b.device)
	set("bindingScale", b.scale)
	set("bindingDeadzone", b.deadzone)
}

// Read all fields together. Input changes are queued, so a command or a
// binding switch can arrive before the last change event is delivered.
func (w *SettingsWorkspace) inputChanged(*document.Element) {
	d := &w.inputs
	if len(d.actions) == 0 {
		return
	}
	a := &d.actions[d.action]
	text := func(id string) string { return w.element(id).UI.ToInput().Text() }
	name, delay, interval := text("gameActionName"), text("repeatDelay"), text("repeatInterval")
	changed := name != a.name || delay != a.delay || interval != a.interval
	a.name, a.delay, a.interval = name, delay, interval
	if len(a.bindings) > 0 {
		b := &a.bindings[d.binding]
		before := *b
		if value := w.element("bindingControl").UI.ToSelect().Value(); value != strings.ToLower(strings.TrimSpace(b.control)) {
			b.control = value
		}
		b.scale, b.device, b.deadzone = text("bindingScale"), text("gamepadDevice"), text("bindingDeadzone")
		if b.source == "Gesture" {
			continuous := !strings.HasPrefix(b.control, "swipe_")
			w.element("momentumRow").UI.SetVisibility(continuous)
			b.momentum = continuous && w.element("bindingMomentum").UI.ToSelect().Value() == "on"
		}
		if before != *b {
			w.element("gameBindings").UI.ToSelect().Caption().SetText(b.label(w.messages()))
			changed = true
		}
	}
	if !changed {
		return
	}
	w.element("gameActions").UI.ToSelect().Caption().SetText(a.name)
	d.dirty = true
	w.inputStatus(w.messages().Label("editor.settings.unsaved", "Unsaved changes. Save to apply on the next game build."))
}

func (w *SettingsWorkspace) saveInputMap() error {
	d := &w.inputs
	cfg, err := d.localizedConfig(w.messages())
	if err != nil {
		return err
	}
	rev, err := pfs.SaveInputActions(w.editor.ProjectFileSystem(), cfg, d.revision)
	if err != nil {
		return inputDiagnostic(w.messages(), err)
	}
	d.revision, d.dirty, d.saved = rev, false, cfg
	w.showInputMap()
	w.inputStatus(w.messages().Label("editor.settings.saved", "Saved. Rebuild the game to use these actions."))
	return nil
}

func (w *SettingsWorkspace) editInputMap(e *document.Element) {
	d := &w.inputs
	id := e.Attribute("id")
	w.inputChanged(nil)
	switch id {
	case "reloadInputMap":
		w.loadInputMap(true)
		return
	case "saveInputMap":
		if err := w.saveInputMap(); err != nil {
			w.inputStatus(err.Error())
		}
		return
	case "newInputAction":
		d.action, d.binding = len(d.actions), 0
		d.actions = append(d.actions, actionFields{name: "Action" + strconv.Itoa(d.action+1), delay: "0", interval: "0"})
	case "gameActions":
		index, err := strconv.Atoi(e.UI.ToSelect().Value())
		if err != nil || index < 0 || index >= len(d.actions) {
			return
		}
		d.action, d.binding = index, 0
	case "removeAction":
		d.actions = slices.Delete(d.actions, d.action, d.action+1)
		d.action, d.binding = max(0, d.action-1), 0
	default:
		a := &d.actions[d.action]
		switch id {
		case "gameBindings":
			index, err := strconv.Atoi(e.UI.ToSelect().Value())
			if err != nil || index < 0 || index >= len(a.bindings) {
				return
			}
			d.binding = index
		case "removeBinding":
			a.bindings = slices.Delete(a.bindings, d.binding, d.binding+1)
			d.binding = max(0, d.binding-1)
		default:
			b := bindingFields{device: "0", scale: "1", deadzone: "0"}
			switch id {
			case "addKey":
				b.source, b.control = "Key", "space"
			case "addButton":
				b.source, b.control = "Button", "bottom"
			case "addGesture":
				b.source, b.control = "Gesture", "pinch"
			case "addAxis":
				b.source, b.control, b.deadzone = "Axis", "left_x", "0.15"
			default:
				return
			}
			d.binding = len(a.bindings)
			a.bindings = append(a.bindings, b)
		}
	}
	if id != "gameActions" && id != "gameBindings" {
		d.dirty = true
	}
	w.showInputMap()
}

// HID validation also runs in games. Render the known editor diagnostics
// without changing the action names or the saved control map.
func inputDiagnostic(m *localization.Messages, err error) error {
	if err == nil || m.Locale() == "" {
		return err
	}
	text := err.Error()
	if text == "input actions changed on disk, reload before saving" {
		return errors.New(m.Label("editor.settings.input.changed", "input actions changed on disk, reload before saving"))
	}
	if name, ok := strings.CutPrefix(text, "duplicate action "); ok {
		return errors.New(m.FormatLabel("editor.settings.input.duplicate", "Duplicate action {name}", localization.Args{"name": name}))
	}
	rest, ok := strings.CutPrefix(text, "action ")
	if !ok {
		return err
	}
	if index, ok := strings.CutSuffix(rest, " needs a name without surrounding spaces"); ok {
		if i, parseErr := strconv.Atoi(index); parseErr == nil {
			return errors.New(m.FormatLabel("editor.settings.input.needName", "Action {index} needs a name without surrounding spaces.", localization.Args{"index": i + 1}))
		}
	}
	name, parseErr := strconv.QuotedPrefix(rest)
	if parseErr != nil {
		return err
	}
	suffix := rest[len(name):]
	switch suffix {
	case " needs at least one binding":
		return errors.New(m.FormatLabel("editor.settings.input.missing", "Action {name} needs at least one binding.", localization.Args{"name": name}))
	case " requires finite nonnegative repeat times":
		return errors.New(m.FormatLabel("editor.settings.input.repeat", "Action {name} requires finite nonnegative repeat times.", localization.Args{"name": name}))
	case " requires repeatInterval when repeatDelay is set":
		return errors.New(m.FormatLabel("editor.settings.input.interval", "Set a repeat interval for action {name} when using a repeat delay.", localization.Args{"name": name}))
	}
	binding, ok := strings.CutPrefix(suffix, " binding ")
	if !ok {
		return err
	}
	number, reason, ok := strings.Cut(binding, " ")
	index, parseErr := strconv.Atoi(strings.TrimSuffix(number, ":"))
	if !ok || parseErr != nil {
		return err
	}
	switch reason {
	case "duplicates an earlier control":
		reason = m.Label("editor.settings.input.duplicateControl", "duplicates an earlier control")
	case "momentum requires a continuous gesture":
		reason = m.Label("editor.settings.input.momentum", "momentum requires a continuous gesture")
	case "deadzone must be in [0,1)":
		reason = m.Label("editor.settings.input.deadzone", "deadzone must be in [0,1)")
	case "scale must be finite":
		reason = m.Label("editor.settings.input.finite", "scale must be finite")
	case "specify exactly one key, button, axis or gesture":
		reason = m.Label("editor.settings.input.one", "specify exactly one key, button, axis or gesture")
	case "device applies only to gamepads":
		reason = m.Label("editor.settings.input.padOnly", "device applies only to gamepads")
	case "deadzone applies only to axes":
		reason = m.Label("editor.settings.input.axisOnly", "deadzone applies only to axes")
	default:
		if max, ok := strings.CutPrefix(reason, "device must be in 0.."); ok {
			reason = m.FormatLabel("editor.settings.input.device", "Gamepad index must be between 0 and {max}.", localization.Args{"max": max})
		}
	}
	return errors.New(m.FormatLabel("editor.settings.input.binding", "Action {name}, binding {index}: {reason}", localization.Args{"name": name, "index": index + 1, "reason": reason}))
}
