package engine

import (
	"testing"

	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing"
)

func TestHostInputTick(t *testing.T) {
	h := NewHost("actions", nil, nil)
	h.Window = &windowing.Window{Keyboard: hid.NewKeyboard()}
	h.Updater, h.LateUpdater = NewUpdater(), NewUpdater()
	input, err := hid.NewActionMap(hid.ActionConfig{{
		Name: "next", Bindings: []hid.Binding{{Key: "N"}}, RepeatInterval: .125,
	}})
	if err != nil {
		t.Fatal(err)
	}
	h.Input = input
	var samples []hid.ActionState
	h.Updater.AddUpdate(func(float64) { samples = append(samples, h.Input.State("next")) })
	h.SetSimulationPaused(true)
	h.Physics().SetFixedTimeStep(.125)
	h.Window.Keyboard.SetKeyDown(hid.KeyboardKeyN)
	h.AdvanceSimulation(2)
	if h.Input.Held("next") || len(samples) != 0 {
		t.Fatal("paused frame sampled input")
	}
	for range 2 {
		h.StepSimulation()
		h.AdvanceSimulation(2)
		h.Window.Keyboard.EndUpdate()
	}
	if len(samples) != 2 || !samples[0].Pressed || samples[1].Pressed || samples[1].Repeats != 1 {
		t.Fatalf("expected one initial press and one fixed-step repeat, got %+v", samples)
	}
}
