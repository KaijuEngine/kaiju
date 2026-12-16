package settings_workspace

import (
	"reflect"
	"testing"

	"kaijuengine.com/platform/hid"
)

func TestInputActionDraft(t *testing.T) {
	want := hid.ActionConfig{
		{Name: "Move", Bindings: []hid.Binding{{Key: "a", Scale: -1}, {Key: "D"}, {Axis: "left_x", Deadzone: .15}}},
		{Name: "Jump", Bindings: []hid.Binding{{Key: "Space"}, {Button: "bottom", Device: 1}}, RepeatInterval: .07, RepeatDelay: .35},
	}
	d := inputFields(want, "revision")
	got, err := d.config()
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("action draft changed values: %+v %v", got, err)
	}
	for name, edit := range map[string]func(*actionFields){
		"incomplete":     func(a *actionFields) { a.interval = "-" },
		"invalid device": func(a *actionFields) { a.bindings[2].device = "1.5" },
		"nonfinite":      func(a *actionFields) { a.bindings[0].scale = "NaN" },
		"deadzone":       func(a *actionFields) { a.bindings[2].deadzone = "1" },
		"duplicate":      func(a *actionFields) { a.name = "Jump" },
	} {
		t.Run(name, func(t *testing.T) {
			d := inputFields(want, "revision")
			edit(&d.actions[0])
			if _, err := d.config(); err == nil {
				t.Error("invalid draft accepted")
			}
		})
	}
}
