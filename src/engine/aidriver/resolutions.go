package aidriver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/build"
)

const resolutionsHelp = "After game.pause(), kaiju.game.check_resolutions{name='bank',sizes={{width=960,height=540},{width=800,height=600}}} captures named checkpoints bank_960x540 etc. at the same tick and restores the logical window size. Optional entities and fields as for checkpoint, hud={minContrast=4.5} checks labels with game.hud. Assert result.passed and inspect cases. The OS must honor each logical size."

type resolutionRequest struct {
	Name             string
	Sizes            []sizeXY
	Entities, Fields []string
	HUD              session.Args
}

func (r resolutionRequest) names(previous map[string]checkpoint) ([]string, error) {
	if len(r.Sizes) == 0 || len(previous)+len(r.Sizes) > MaxCheckpoints {
		return nil, fmt.Errorf("supply sizes within the %d checkpoint limit", MaxCheckpoints)
	}
	seen := map[string]bool{}
	for name := range previous {
		seen[strings.ToLower(name)] = true
	}
	var names []string
	for _, s := range r.Sizes {
		if s.Width < 64 || s.Height < 64 || s.Width > MaxCheckpointSide || s.Height > MaxCheckpointSide {
			return nil, errors.New("resolution width and height must be 64..4096")
		}
		name := fmt.Sprintf("%s_%dx%d", r.Name, s.Width, s.Height)
		if r.Name == "" || !ValidCheckpointName(name) || seen[strings.ToLower(name)] {
			return nil, fmt.Errorf("invalid or duplicate checkpoint name %q", name)
		}
		seen[strings.ToLower(name)] = true
		names = append(names, name)
	}
	return names, nil
}

func (b *batch) checkResolutions(raw []byte) (result any, err error) {
	var req resolutionRequest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		return nil, err
	}
	names, err := req.names(b.checkpoints)
	if err != nil {
		return nil, err
	}
	if b.pausedAt == nil {
		return nil, errors.New("call game.pause() in this script before game.check_resolutions")
	}
	if req.HUD != nil && !build.Ai_driver {
		return nil, errors.New("HUD validation requires game.hud")
	}
	h := b.d.host
	type snapshot struct {
		sizeXY
		simulationStatus
	}
	state := func(ctx context.Context) (snapshot, error) {
		return dispatch(ctx, h, func(ch chan snapshot) {
			ch <- snapshot{sizeXY{h.Window.Width(), h.Window.Height()}, simulationState(h)}
		})
	}
	original, err := state(b.ctx)
	if err != nil {
		return nil, err
	}
	if !original.Paused || original.Frame < b.pausedAt.Frame {
		return nil, errors.New("simulation is no longer paused")
	}
	tick := original.Frame - b.pausedAt.Frame
	checkSize := func(ctx context.Context, s sizeXY) error {
		after, err := state(ctx)
		if err != nil {
			return err
		}
		if after.sizeXY != s {
			return fmt.Errorf("requested %dx%d window, got %dx%d", s.Width, s.Height, after.Width, after.Height)
		}
		if !after.Paused || after.Frame != original.Frame {
			return errors.New("simulation advanced during resolution check")
		}
		return nil
	}
	resize := func(ctx context.Context, s sizeXY) error {
		if _, err := dispatch(ctx, h, func(ch chan resizeResult) {
			(&resizeCommand{width: s.Width, height: s.Height, settle: 3, reply: ch}).apply(b.d)
		}); err != nil {
			return err
		}
		return checkSize(ctx, s)
	}
	// Cancellation must not strand the user's window at a test size.
	defer func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(b.ctx), 2*time.Second)
		defer cancel()
		if restoreErr := resize(ctx, original.sizeXY); restoreErr != nil {
			err = errors.Join(err, fmt.Errorf("restore window: %w", restoreErr))
		}
	}()
	cases := make([]session.Args, 0, len(names))
	passed := true
	for i, name := range names {
		if err := resize(b.ctx, req.Sizes[i]); err != nil {
			return nil, err
		}
		data, err := json.Marshal(checkpointRequest{Name: name, Tick: &tick, Entities: req.Entities, Fields: req.Fields, HUD: req.HUD})
		if err != nil {
			return nil, err
		}
		captured, err := b.checkpoint(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if err := checkSize(b.ctx, req.Sizes[i]); err != nil {
			return nil, err
		}
		entry := session.Args{"name": name, "window": req.Sizes[i], "state": captured}
		if req.HUD != nil {
			hud := captured.(session.Args)["hud"]
			entry["hud"] = hud
			passed = passed && hud.(session.Args)["passed"] == true
		}
		cases = append(cases, entry)
	}
	return session.Args{"passed": passed, "cases": cases}, nil
}
