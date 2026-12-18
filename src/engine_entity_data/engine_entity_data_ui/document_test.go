package engine_entity_data_ui

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing"
)

func TestStageScreenControllerNavigation(t *testing.T) {
	db := assets.NewMockDB(map[string][]byte{"ui": []byte(`<kui version="1"><action name="choose"/><body key="root">
        <button key="first" id="first" onclick="choose">One</button>
        <button key="locked" id="locked" disabled onclick="choose">Two</button>
        <button key="last" id="last" onclick="choose">Three</button>
    </body></kui>`)})
	host := engine.NewHost("ui", nil, db)
	host.Window = &windowing.Window{}
	host.UILateUpdater = engine.NewUpdater()
	entity := engine.NewEntity(host.WorkGroup())
	cfg := UIDocumentEntityData{Document: "ui", NextAction: "Forward", PreviousAction: "Back", ConfirmAction: "Pick"}
	if err := cfg.attach(entity, host); err != nil {
		t.Fatal(err)
	}
	defer entity.OnDestroy.Execute()
	screen := Current(entity)
	if screen == nil {
		t.Fatal("missing document")
	}
	chosen := ""
	screen.OnAction.Add(func(a Action) { chosen = a.Name + "." + a.Element.Attribute("id") })
	keys := &host.Window.Keyboard
	pad := hid.NewGamepad()
	pad.Connected(0)
	actions, err := hid.NewActionMap(hid.ActionConfig{
		{Name: "Forward", Bindings: []hid.Binding{{Button: "down"}}},
		{Name: "Back", Bindings: []hid.Binding{{Button: "up"}}},
		{Name: "Pick", Bindings: []hid.Binding{{Button: "bottom"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	press := func(button hid.GamepadButton) {
		pad.SetButtonDown(0, button)
		actions.Update(keys, &pad, .016)
		cfg.navigate(screen.Document, actions)
		pad.EndUpdate()
		pad.SetButtonUp(0, button)
		actions.Update(keys, &pad, .016)
		pad.EndUpdate()
	}
	press(hid.GamepadButtonDown)
	press(hid.GamepadButtonDown)
	press(hid.GamepadButtonActionBottom)
	if chosen != "choose.last" {
		t.Fatal("did not skip disabled control", chosen)
	}
	press(hid.GamepadButtonUp)
	press(hid.GamepadButtonActionBottom)
	if chosen != "choose.first" {
		t.Fatal("expected reverse focus", chosen)
	}
	screen.Document.PauseKeyboardNavigation(true)
	chosen = ""
	press(hid.GamepadButtonActionBottom)
	if chosen != "" {
		t.Fatal("paused keyboard navigation bypassed by controller")
	}
}
