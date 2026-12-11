package document

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/platform/windowing"
)

func TestResetButtonRestoresOnlyAssociatedControls(t *testing.T) {
	host := engine.NewHost("form reset", nil, assets.NewMockDB(nil))
	host.Window = &windowing.Window{}
	host.UILateUpdater = engine.NewUpdater()
	man := &ui.Manager{Host: host}
	man.Group.Attach(host)
	doc := DocumentFromHTMLString(man, `
		<form id="picks">
			<input id="pick" type="checkbox" checked>
			<input id="early" name="show" type="radio" checked>
			<input id="late" name="show" type="radio" checked>
			<input id="outside" type="checkbox" form="other">
		</form>
		<form id="other"></form>
		<input id="extra" type="checkbox" form="picks">
		<button id="reset" type="RESET" form="picks">Clear picks</button>`, nil, nil)
	get := func(id string) *ui.UI {
		t.Helper()
		e, ok := doc.GetElementById(id)
		if !ok {
			t.Fatalf("missing element %q", id)
		}
		return e.UI
	}
	for id, value := range map[string]bool{"pick": false, "early": true, "late": false, "outside": true, "extra": true} {
		get(id).ToCheckbox().SetCheckedWithoutEvent(value)
	}
	for _, e := range doc.Elements {
		e.UI.AddEvent(ui.EventTypeChange, func() { t.Errorf("reset fired a change event on %q", e.Attribute("id")) })
	}
	get("reset").ExecuteEvent(ui.EventTypeClick)
	host.UILateUpdater.Update(0)
	for id, want := range map[string]bool{"pick": true, "early": false, "late": true, "outside": true, "extra": false} {
		if got := get(id).ToCheckbox().IsChecked(); got != want {
			t.Errorf("%s checked=%t, want %t", id, got, want)
		}
	}
}
