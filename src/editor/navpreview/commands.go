package navpreview

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"kaijuengine.com/editor/project/navcook"
	"kaijuengine.com/engine/navdebug"
	nav "kaijuengine.com/engine/systems/navigation"
)

type PanelState struct {
	Open      bool   `json:"open"`
	Tab       string `json:"tab"`
	Collapsed bool   `json:"collapsed"`
}

type PanelControl func(open *bool, tab string, collapsed *bool) PanelState

func (c *Controller) Inspect(panel PanelControl) State {
	s := c.State()
	if panel != nil {
		p := panel(nil, "", nil)
		s.Panel = &p
	}
	return s
}

// Apply patches the same view state used by the interactive panel. Validate
// the entire command before releasing the previous probe or scheduling work.
func (c *Controller) Apply(args map[string]any, panel PanelControl) (State, error) {
	var patch struct {
		navdebug.Options
		Panel       *bool
		Tab         string
		Collapsed   *bool
		Start, Goal []float32
		Action      string
	}
	patch.Options = c.State().Options
	patch.Visible = true
	for k, v := range args {
		if v == nil {
			return State{}, fmt.Errorf("empty overlay field %s", k)
		}
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return State{}, err
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err = d.Decode(&patch); err != nil {
		return State{}, err
	}
	if (patch.Panel != nil || patch.Collapsed != nil || patch.Tab != "") && panel == nil {
		return State{}, fmt.Errorf("panel requires the Stage workspace")
	}
	switch patch.Tab {
	case "", "surfaces", "planner", "baker":
	default:
		return State{}, fmt.Errorf("expected surfaces, planner or baker tab")
	}
	path := patch.Start != nil || patch.Goal != nil
	if path {
		for _, v := range [][]float32{patch.Start, patch.Goal} {
			if len(v) != 3 {
				return State{}, fmt.Errorf("supply both start and goal as three coordinates")
			}
			for _, x := range v {
				if x < -1e6 || x > 1e6 {
					return State{}, fmt.Errorf("overlay point outside world bounds")
				}
			}
		}
	}
	switch patch.Action {
	case "", "bake", "rebuild":
	case "pick", "clearProbe", "clear":
		if path {
			return State{}, fmt.Errorf("start and goal conflict with %s", patch.Action)
		}
		if patch.Action == "pick" && panel == nil {
			return State{}, fmt.Errorf("pick requires the Stage workspace")
		}
	default:
		return State{}, fmt.Errorf("expected bake, rebuild, pick, clearProbe or clear")
	}
	if !patch.Visible && (path || patch.Action != "") {
		return State{}, fmt.Errorf("cannot combine visible=false with a probe or action")
	}
	if err = c.Configure(patch.Options); err != nil {
		return State{}, err
	}
	switch patch.Action {
	case "clear":
		c.Clear()
	case "bake", "rebuild":
		c.Bake(patch.Action == "rebuild")
	case "pick":
		c.BeginProbe()
	case "clearProbe":
		c.ClearProbe()
	}
	if path {
		c.BeginProbe()
		c.Pick(nav.ToVec3(nav.Position(patch.Start)))
		c.Pick(nav.ToVec3(nav.Position(patch.Goal)))
	}
	s := c.State()
	if panel != nil {
		p := panel(patch.Panel, patch.Tab, patch.Collapsed)
		s.Panel = &p
	}
	return s, nil
}

// Offline builds a private snapshot without retaining host or GPU objects.
func Offline(ctx context.Context, in *navcook.Input, previous State, args map[string]any) (navdebug.Frame, State, error) {
	c := Controller{state: previous}
	p := build(ctx, in, nil)
	if p.err != nil {
		return navdebug.Frame{}, State{}, p.err
	}
	c.State()
	c.install(p)
	c.state.Options.Visible = true
	if _, err := c.Apply(args, nil); err != nil {
		return navdebug.Frame{}, State{}, err
	}
	if !c.state.Options.Visible {
		return navdebug.Frame{}, c.State(), nil
	}
	c.state.Status = "ready"
	f := c.Frame()
	return f, c.State(), nil
}
