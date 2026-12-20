package ui

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
)

func TestCheckboxAppearance(t *testing.T) {
	host := engine.NewHost("checkbox", nil, assets.NewMockDB(nil))
	host.Window = &windowing.Window{}
	man := &Manager{Host: host}
	cb := man.Add().ToCheckbox()
	cb.Init()
	assertTile := func(step string, column, row int) {
		t.Helper()
		// Shader UVs start at the bottom left, atlas rows at the top left.
		want := matrix.Vec4{matrix.Float(column) / 4, matrix.Float(3-row) / 4, 0.25, 0.25}
		if got := cb.shaderData.UVs; got != want {
			t.Fatalf("%s: UVs %v, want %v", step, got, want)
		}
	}
	assertTile("initial", 0, 0)
	cb.flags.setHovering()
	cb.Base().ExecuteEvent(EventTypeEnter)
	assertTile("hover", 1, 0)
	cb.flags.setIsDown()
	cb.Base().ExecuteEvent(EventTypeDown)
	assertTile("pressed", 2, 0)
	cb.flags.resetHovering()
	cb.Base().ExecuteEvent(EventTypeExit)
	assertTile("drag out", 0, 0)
	cb.flags.setHovering()
	cb.Base().ExecuteEvent(EventTypeEnter)
	assertTile("drag back", 2, 0)
	cb.flags.resetIsDown()
	cb.Base().ExecuteEvent(EventTypeUp)
	cb.Base().ExecuteEvent(EventTypeClick)
	assertTile("checked", 1, 1)

	// Markup updates disabled through UI, while native callers can use Checkbox.
	cb.Base().SetDisabled(true)
	cb.Base().ExecuteEvent(EventTypeClick)
	assertTile("disabled click", 3, 1)
	cb.SetCheckedWithoutEvent(false)
	assertTile("disabled reset", 3, 0)
	cb.SetDisabled(false)
	assertTile("enabled", 0, 0)

	cb.SetRadio(true)
	assertTile("radio", 0, 2)
	cb.Base().ExecuteEvent(EventTypeClick)
	cb.Base().ExecuteEvent(EventTypeClick)
	assertTile("radio stays selected", 0, 3)
	clone := cb.Base().Clone(nil).ToCheckbox()
	if !clone.IsChecked() || clone.shaderData.UVs != cb.shaderData.UVs {
		t.Fatal("cloning a selected radio lost its state or appearance")
	}
}
