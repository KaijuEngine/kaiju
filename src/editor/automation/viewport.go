package automation

import (
	"errors"
	"fmt"

	"kaijuengine.com/automation/renderdiag"
	"kaijuengine.com/rendering"
)

// ViewportState is a main-thread snapshot. A command checks it again at
// commit so a script cannot overwrite an artist's simultaneous edits.
type ViewportState struct {
	Configured, Saved rendering.ViewportDisplay
	Lighting          bool
}

type viewportDraft struct {
	before  ViewportState
	display rendering.ViewportDisplay
}

// Select on the capture target alone. A caller cannot inject a display
// object into production captures or profiles through capture options.
func (w *workspace) captureDisplay(a Args) *rendering.ViewportDisplay {
	if a["target"] == "viewport" {
		d := w.display
		return &d
	}
	return nil
}

func (b *batch) viewportCall(name string, a Args) (any, error) {
	if b.viewport == nil {
		state := ViewportState{Configured: b.workspace.display, Saved: rendering.DefaultViewportDisplay()}
		if b.live {
			value, err := b.a.Invoke(b.ctx, "viewport.display", nil)
			if err != nil {
				return nil, err
			}
			var ok bool
			if state, ok = value.(ViewportState); !ok {
				return nil, errors.New("editor viewport display unavailable")
			}
		}
		b.viewport = &viewportDraft{before: state, display: state.Configured}
	}
	d := b.viewport
	next := d.display
	switch name {
	case "viewport.display", "viewport.reset":
		if len(a) != 0 {
			return nil, fmt.Errorf("%s takes no arguments", name)
		}
		if name == "viewport.reset" {
			next = d.before.Saved
		}
	case "viewport.preset":
		preset, ok := a["name"].(string)
		if !ok || len(a) != 1 {
			return nil, errors.New("expected a viewport preset name")
		}
		p, err := rendering.ViewportPreset(preset)
		if err != nil {
			return nil, err
		}
		p.ViewDistance = next.ViewDistance
		next = p
	case "viewport.configure":
		for key, v := range a {
			if key == "viewDistance" {
				if err := readNumber(v, &next.ViewDistance); err != nil {
					return nil, errors.New("viewDistance must be a number")
				}
				continue
			}
			if key == "helpers" {
				on, ok := v.(bool)
				if !ok {
					return nil, errors.New("helpers must be a boolean")
				}
				next.Helpers = on
				continue
			}
			group, ok := v.(Args)
			if !ok {
				return nil, fmt.Errorf("expected a settings table for %s", key)
			}
			var target any
			switch key {
			case "grid":
				target = &next.Grid
			case "markers":
				target = &next.Markers
			case "environment":
				target = &next.Environment
			default:
				return nil, fmt.Errorf("unknown viewport setting %q", key)
			}
			if err := renderdiag.PatchGroup(key, group, target); err != nil {
				return nil, err
			}
		}
	}
	if err := next.Validate(); err != nil {
		return nil, err
	}
	d.display = next
	return Args{"configured": next, "effective": next.Effective(d.before.Lighting), "lighting": d.before.Lighting}, nil
}
