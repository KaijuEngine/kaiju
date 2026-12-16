package aidriver

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"maps"
	"path/filepath"
	"regexp"
	"strings"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/build"
)

const (
	MaxCheckpoints     = 16
	MaxCheckpointBytes = 16 << 20 // All PNGs in one response, before base64 encoding.
	MaxCheckpointSide  = 4096
)

var checkpointName = regexp.MustCompile("^[a-zA-Z0-9_-]{1,64}$")

func ValidCheckpointName(name string) bool {
	return checkpointName.MatchString(name) && filepath.IsLocal(name+".png")
}

type checkpointRequest struct {
	Name             string
	Width, Height    int
	Tick             *uint64
	Entities, Fields []string
	Region           *CheckpointRegion
	HUD              session.Args
}

// CheckpointRegion uses physical pixels from the upper left. Keep the entire
// PNG for review even when only this rectangle gates the comparison.
type CheckpointRegion struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

func (r CheckpointRegion) Bounds(w, h int) (image.Rectangle, error) {
	if r.Width < 1 || r.Height < 1 || r.X < 0 || r.Y < 0 || r.X > w-r.Width || r.Y > h-r.Height {
		return image.Rectangle{}, fmt.Errorf("checkpoint region must fit within %dx%d framebuffer", w, h)
	}
	return image.Rect(r.X, r.Y, r.X+r.Width, r.Y+r.Height), nil
}

type checkpoint struct {
	State session.Args `json:"state"`
	PNG   []byte       `json:"png"`
}

// Keep the binary payload out of Lua. Only the local CLI decides whether and
// where to store the images. A failed script publishes no checkpoints.
func (b *batch) Details() session.Args {
	if len(b.checkpoints) == 0 {
		return nil
	}
	return session.Args{"checkpoints": b.checkpoints}
}

func (b *batch) checkpoint(data []byte) (any, error) {
	var req checkpointRequest
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		return nil, err
	}
	if !ValidCheckpointName(req.Name) {
		return nil, errors.New("checkpoint name must be 1-64 letters, digits, hyphens or underscores")
	}
	if len(b.checkpoints) >= MaxCheckpoints || len(req.Entities) > 64 {
		return nil, errors.New("limit of 16 checkpoints per script and 64 entities per checkpoint")
	}
	for k := range b.checkpoints {
		if strings.EqualFold(k, req.Name) {
			return nil, fmt.Errorf("duplicate checkpoint %q", req.Name)
		}
	}
	if b.pausedAt == nil {
		return nil, errors.New("call game.pause() in this script before game.checkpoint")
	}
	if req.HUD != nil && !build.Ai_driver {
		return nil, errors.New("HUD validation requires game.hud")
	}
	if len(req.Fields) == 0 {
		req.Fields = []string{"active", "position", "rotation", "scale"}
	}
	for _, field := range req.Fields {
		switch field {
		case "active", "position", "rotation", "scale", "children", "velocity", "awake", "render":
		default:
			return nil, fmt.Errorf("unsupported checkpoint field %q", field)
		}
	}
	return b.captureCheckpoint(req, true)
}

func (b *batch) captureCheckpoint(req checkpointRequest, retry bool) (any, error) {
	type snapshot struct {
		state session.Args
		err   error
	}
	snap, err := dispatch(b.ctx, b.d.host, func(ch chan snapshot) {
		w := b.d.host.Window
		width, height := b.d.framebufferSize(w.Width(), w.Height())
		state, err := b.d.checkpointState(*b.pausedAt, req, width, height)
		ch <- snapshot{state, err}
	})
	if err != nil {
		return nil, err
	}
	if snap.err != nil {
		return nil, fmt.Errorf("checkpoint %s: %w", req.Name, snap.err)
	}
	image, err := Capture(b.ctx, b.d.host, session.Args{"target": "window", "settle": 2})
	if err != nil {
		return nil, err
	}
	size := image.Data.(session.Args)
	if size["width"] != snap.state["width"] || size["height"] != snap.state["height"] {
		// A logical resize may finish before the renderer publishes the new
		// framebuffer. Discard the mismatched pair and re-sample once at the
		// same simulation tick, without injecting input or stepping the game.
		if retry {
			tick := snap.state["tick"].(uint64)
			req.Tick = &tick
			return b.captureCheckpoint(req, false)
		}
		return nil, fmt.Errorf("checkpoint %s: framebuffer changed from %dx%d to %dx%d during capture", req.Name, snap.state["width"], snap.state["height"], size["width"], size["height"])
	}
	result := snap.state
	if req.HUD != nil {
		hud, err := b.execute("game.hud", req.HUD)
		if err != nil {
			return nil, err
		}
		// Keep the live HUD frame for callers of check_resolutions. Only the
		// persisted state must ignore host frames at the same simulation tick.
		result = maps.Clone(snap.state)
		result["hud"] = hud
		stable := maps.Clone(hud.(session.Args))
		delete(stable, "frame")
		snap.state["hud"] = stable
	}
	b.imageBytes += len(image.PNG)
	if b.imageBytes > MaxCheckpointBytes {
		return nil, errors.New("checkpoint images exceed 16 MiB per script")
	}
	if b.checkpoints == nil {
		b.checkpoints = make(map[string]checkpoint)
	}
	b.checkpoints[req.Name] = checkpoint{snap.state, image.PNG}
	return result, nil
}

// Read all gameplay data in one main-thread callback. The relative clock omits
// real-time frames spent starting the game and connecting to its MCP endpoint.
func (d *driver) checkpointState(start simulationStatus, req checkpointRequest, w, height int) (session.Args, error) {
	h := d.host
	now := simulationState(h)
	if !now.Paused || now.Frame < start.Frame || now.Step != start.Step {
		return nil, errors.New("simulation must remain paused with a fixed timestep")
	}
	tick := now.Frame - start.Frame
	if req.Tick != nil && *req.Tick != tick {
		return nil, fmt.Errorf("expected tick %d, got %d", *req.Tick, tick)
	}
	if w < 1 || height < 1 || w > MaxCheckpointSide || height > MaxCheckpointSide {
		return nil, fmt.Errorf("checkpoint framebuffer %dx%d outside 1..4096", w, height)
	}
	if (req.Width != 0 || req.Height != 0) && (req.Width != w || req.Height != height) {
		return nil, fmt.Errorf("expected %dx%d framebuffer, got %dx%d", req.Width, req.Height, w, height)
	}
	entities := session.Args{}
	for _, id := range req.Entities {
		entity, err := lookupEntity(h, id)
		if err != nil {
			return nil, err
		}
		values := describeEntity(h, entity)
		selected := session.Args{}
		for _, field := range req.Fields {
			if field == "render" {
				selected[field] = inspectDrawings(h, entity)
				continue
			}
			v, ok := values[field]
			if !ok {
				return nil, fmt.Errorf("entity %q lacks %s", id, field)
			}
			selected[field] = v
		}
		entities[id] = selected
	}
	camera := h.PrimaryCamera()
	state := session.Args{
		"tick": tick, "step": now.Step, "width": w, "height": height,
		"camera":   session.Args{"view": camera.View(), "projection": camera.Projection()},
		"entities": entities,
	}
	if req.Region != nil {
		if _, err := req.Region.Bounds(w, height); err != nil {
			return nil, err
		}
		state["region"] = *req.Region
	}
	return state, nil
}
