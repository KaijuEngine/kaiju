package automation

import (
	"context"
	"errors"
	"fmt"
	"time"

	"kaijuengine.com/editor/project"
)

type studioSequence struct {
	Preset        string
	Revision      string
	Backdrop      string
	Data          Args
	Width, Height int
	DPR, Time     float64
	Measure       []string
	Steps         []StudioStep
}

type StudioStep struct {
	Op      string   `json:"op"`
	X       *float32 `json:"x,omitempty"`
	Y       *float32 `json:"y,omitempty"`
	Delta   float32  `json:"delta,omitempty"`
	Seconds float64  `json:"seconds,omitempty"`
}

// Only navigation keys and pointer samples inside the private surface are
// exposed to scripts. They never receive a handle to the editor window.
func (s studioSequence) inputs() ([]StudioInput, error) {
	if len(s.Steps) > 32 || len(s.Measure) > 32 {
		return nil, errors.New("ui.play allows 32 steps and 32 measured paths")
	}
	idle := StudioInput{X: -1, Y: -1, Delta: 1.0 / 60}
	var out []StudioInput
	for _, step := range s.Steps {
		switch step.Op {
		case "move", "click", "scroll":
			if step.X == nil || step.Y == nil || !(*step.X >= 0 && *step.Y >= 0 && *step.X < float32(s.Width) && *step.Y < float32(s.Height)) {
				return nil, errors.New("provide x,y inside the UI viewport")
			}
			idle.X, idle.Y = *step.X, *step.Y
			out = append(out, idle)
			press, release := idle, idle
			if step.Op == "click" {
				press.Down, release.Up = true, true
				out = append(out, press, release)
			} else if step.Op == "scroll" {
				if !(step.Delta >= -100 && step.Delta <= 100) {
					return nil, errors.New("expected scroll delta in -100..100")
				}
				press.ScrollY = step.Delta
				out = append(out, press)
			}
		case "Tab", "Shift+Tab", "Enter", "Escape", "Space":
			key := idle
			key.Navigate = step.Op
			out = append(out, key)
		case "wait":
			if !(step.Seconds > 0 && step.Seconds <= 2) {
				return nil, errors.New("wait requires up to two seconds")
			}
			for left := step.Seconds; left > 0; left -= .25 {
				wait := idle
				wait.Delta = min(.25, left)
				out = append(out, wait)
			}
		default:
			return nil, fmt.Errorf("unknown ui.play step %q", step.Op)
		}
	}
	if len(out) > 96 {
		return nil, errors.New("ui.play exceeds 96 frames")
	}
	pause := idle
	pause.Pause = true
	return append(out, idle, pause), nil
}

func (b *batch) playUI(a Args) (Args, error) {
	opts := studioSequence{Width: 1280, Height: 720, DPR: 1}
	if err := materialDecode(a, &opts); err != nil {
		return nil, err
	}
	draft := b.ui.doc
	if draft == nil || opts.Revision != draft.Revision() {
		return nil, errors.New("ui.play requires the current draft revision")
	}
	if a["width"] == nil && a["height"] == nil && b.doc.Files != nil {
		w, h, err := project.SavedPreview(b.doc.Files.Root, opts.Preset, opts.Width, opts.Height)
		if err != nil {
			return nil, err
		}
		opts.Width, opts.Height = w, h
	}
	inputs, err := opts.inputs()
	if err != nil {
		return nil, err
	}
	if opts.Data == nil {
		opts.Data = b.ui.data
	}
	s := draft.Clone()
	compiled, err := s.Compile(b.doc, opts.Data)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(b.ctx, 30*time.Second)
	defer cancel()
	input := make(chan StudioInput, len(inputs))
	for _, cmd := range inputs {
		input <- cmd
	}
	frames := make(chan UIPlayFrame, 1)
	done := make(chan error, 1)
	root := b.doc.Files.Root.Name()
	go func() {
		view := StudioView{Width: opts.Width, Height: opts.Height, Seconds: opts.Time, DPR: opts.DPR, Backdrop: opts.Backdrop}
		done <- view.Play(ctx, root, compiled.HTML, compiled.Actions, input, frames)
	}()
	events := []string{}
	for {
		select {
		case err := <-done:
			return nil, err
		case <-ctx.Done():
			return nil, ctx.Err()
		case f := <-frames:
			events = append(events, f.Actions...)
			if len(events) > 256 {
				return nil, errors.New("too many UI action events")
			}
			if !f.Paused {
				continue
			}
			if err = s.Check(b.doc); err != nil {
				return nil, err
			}
			metrics := Args{}
			for _, path := range opts.Measure {
				m, ok := f.Metrics[path]
				if !ok {
					return nil, fmt.Errorf("missing UI path %q", path)
				}
				metrics[path] = m
			}
			return Args{"revision": s.Revision(), "time": f.Seconds, "actions": events, "focus": f.Focus, "metrics": metrics, "simulated": true}, nil
		}
	}
}
