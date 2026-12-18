package aidriver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"

	"kaijuengine.com/automation/components"
	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/automation/shapequery"
	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/component_schema/go_binding"
	shapes "kaijuengine.com/engine_entity_data/engine_entity_data_shape2d"
	"kaijuengine.com/rendering"
)

// Start is called only by the ai_driver bootstrap. An instrumented game still
// requires a secret from its launcher before accepting requests.
func Start(host *engine.Host) {
	if build.Editor || host == nil || host.Window == nil {
		return
	}
	port := 7777
	if s := os.Getenv("AI_DRIVER_PORT"); s != "" {
		var err error
		if port, err = strconv.Atoi(s); err != nil || port < 0 || port > 65535 {
			slog.Error("Invalid AI_DRIVER_PORT")
			return
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	srv, err := session.Listen(ctx, port, os.Getenv("KAIJU_MCP_TOKEN"), NewSession(host).Handler())
	if err != nil {
		cancel()
		slog.Error("Game MCP disabled", "error", err)
		return
	}
	// Bootstrap starts us before the game registers its first update. Pause
	// only after a controller can connect, so failed startup can't strand it.
	if os.Getenv("AI_DRIVER_PAUSED") == "1" {
		if os.Getenv("AI_DRIVER_SCRIPTED_INPUT") == "1" {
			host.Window.EnableScriptedInput()
		}
		if hz, err := strconv.Atoi(os.Getenv("AI_DRIVER_FIXED_HZ")); err == nil && hz > 0 && hz <= 240 {
			host.FixedClock().SetFixedTimeStep(1 / float64(hz))
		}
		host.SetSimulationPaused(true)
	}
	slog.Info("Game MCP listening", "address", srv.Addr)
	if port == 0 {
		// Only the parent launcher uses an ephemeral listener. Never print its token.
		fmt.Fprintln(os.Stdout, "KAIJU_GAME_MCP_READY="+srv.Addr)
	}
	host.OnClose.Add(cancel)
}

// NewSession binds gameplay operations to a running host on its main thread.
// Network transport is optional, so local tests can exercise the same API.
func NewSession(host *engine.Host) session.Session {
	d := &driver{host: host, focused: true}
	host.Window.OnActivate.Add(func() { d.focused = true })
	host.Window.OnDeactivate.Add(func() { d.focused = false })
	s := session.Session{Mode: "game", Capabilities: []string{"game", "capture", "input", "simulation", "gamepad", "timeline", "game.checkpoint"}, Operations: []session.Operation{
		{Name: "session", Effect: session.Read, Usage: "kaiju.session() returns game session metadata and capabilities."},
		{Name: "game.checkpoint", Effect: session.Command, Bind: true, Usage: "After kaiju.game.pause(), kaiju.game.checkpoint{name='start',entities={'Hero'},fields={'active','render'},hud={minContrast=4.5}} returns relative tick, step, framebuffer size, camera and entities. Optional tick, width and height assert expected values. Defaults to active, position, rotation and scale. Add render for drawing diagnostics and hud for game.hud checks. Compare PNGs with test --checkpoints DIR or editor playtest sheets. Optional region={x=0,y=0,width=320,height=80} restricts image comparison to framebuffer pixels from the top left."},
		{Name: "game.tile", Effect: session.Read, Bind: true, Usage: "kaiju.game.tile{id='Ground',x=-1,y=0} inspects the cell and tile, occupied, chunk, world origin and center."},
		{Name: "game.query2d", Effect: session.Read, Bind: true, Usage: "kaiju.game.query2d{pointer=true} tests active Shape 2D regions without requiring physics. Alternatively pass point, min/max or from/to in world units."},
		{Name: "game.tiles", Effect: session.Read, Bind: true, Usage: "kaiju.game.tiles{id='Ground'} inspects a layer, its grid, count, sorting, visibility and occupied chunk bounds."},
		{Name: "game.body2d", Effect: session.Read, Bind: true, Usage: "kaiju.game.body2d{id='Player'} inspects an XY body, velocity, grounding and contacts from the last fixed tick."},
		{Name: "game.physics2d", Effect: session.Read, Bind: true, Usage: "kaiju.game.physics2d{} reports active world counts and the last fixed tick's contact diagnostics."},
		{Name: "game.ray2d", Effect: session.Read, Bind: true, Usage: "kaiju.game.ray2d{from={0,4},to={0,-2},mask=1} finds the nearest enabled 2D body boundary in world XY."},
		{Name: "game.timeline", Effect: session.Read, Bind: true, Usage: "kaiju.game.timeline{id='Player'} returns clip name, duration, playing state, time, mode and speed. Optional kind chooses sequence, timeline or sprite in that priority. Sequences include samples, eventCount and lastEvent. Sprite clips include frame. Rigged sprites include rigAttachments by stable ID and visible bounds, both in world coordinates."},
		{Name: "game.play", Effect: session.Command, Bind: true, Usage: "kaiju.game.play{id='Player'} plays or resumes an entity timeline. A completed once clip restarts."},
		{Name: "game.pause_timeline", Effect: session.Command, Bind: true, Usage: "kaiju.game.pause_timeline{id='Player'} pauses just the selected sequence, transform timeline or sprite animation."},
		{Name: "game.seek", Effect: session.Command, Bind: true, Usage: "kaiju.game.seek{id='Player',time=0.5} pauses and applies the pose in seconds without events or audio. Optional kind selects sequence, timeline or sprite."},
		{Name: "game.state", Effect: session.Read, Usage: "kaiju.game.state() returns window, framebuffer, scale, frame, simulation {paused,frame,seconds,step} and optional gameplay values from the game's PlaytestState() map[string]any."},
		{Name: "game.actions", Effect: session.Read, Bind: true, Usage: "kaiju.game.actions() returns {configured,frame,actions} for the last simulation tick. Each named action has value, pressed, released, held, repeated and repeats. Pause before injecting input for deterministic checks."},
		{Name: "game.pause", Effect: session.Command, Usage: "kaiju.game.pause() pauses gameplay and physics. UI and host callbacks continue."},
		{Name: "game.resume", Effect: session.Command, Usage: "kaiju.game.resume() resumes real-time updates"},
		{Name: "game.step", Effect: session.Command, Usage: "kaiju.game.step(n) pauses, runs n fixed simulation steps and returns the simulation status"},
		{Name: "game.entity", Effect: session.Read, Usage: "kaiju.game.find(idOrUniqueName) returns transform, name and physics state where available"},
		{Name: "game.list", Effect: session.Read, Usage: "kaiju.game.list({query='Player',limit=100}) lists registered entities by name or ID substring"},
		{Name: "game.input", Effect: session.Command, Usage: "kaiju.game.input({actions={{type='key_press',key='Space'}}}) or kaiju.game.press(key), hold(key,frames). While paused each input frame advances the simulation one fixed tick."},
		{Name: "game.record", Effect: session.Command, Usage: "local tape=kaiju.game.record(function() kaiju.game.press('W') end) records input, step and checkpoint calls. Use kaiju.game.replay(tape) in a fresh script to repeat them."},
		{Name: "game.gamepad", Usage: "kaiju.game.input({actions={{type='gamepad_press',button='bottom',device=0},{type='gamepad_axis',axis='left_x',value=1}}})"},
		{Name: "game.resize", Effect: session.Command, Usage: "kaiju.game.resize({width=1280,height=720})"},
		{Name: "game.quit", Effect: session.Command, Usage: "kaiju.game.quit() closes this game"},
	}, Begin: func(ctx context.Context) session.Batch { return &batch{ctx: ctx, d: d} }, Capture: func(ctx context.Context, a session.Args) (mcp.Result, error) { return Capture(ctx, host, a) }}
	s.Describe = describeOperation
	s.Capabilities = append(s.Capabilities, "lighting", "render.regression", "game.actions", "capture.targets", "game.check_resolutions")
	s.Operations = append(s.Operations, session.Operation{Name: "capture.targets", Effect: session.Read, Bind: true, Usage: "kaiju.capture.targets() lists game and window PNG fields. Pass target to inspect one."})
	s.Operations = append(s.Operations, session.Operation{Name: "game.check_resolutions", Effect: session.Command, Bind: true, Usage: resolutionsHelp})
	s.Operations = append(s.Operations, lightingOperations...)
	if build.Ai_driver {
		s.Capabilities = append(s.Capabilities, "game.audio")
		s.Operations = append(s.Operations,
			session.Operation{Name: "game.audio", Effect: session.Read, Bind: true, Usage: "kaiju.game.audio{after=0} returns sources, events, cursor, historyLost and mixer. Optional id (entity ID or name), trigger and limit (1..500 sources). Events are the newest 128 Stage playback transitions."},
			session.Operation{Name: "game.audio_mix", Effect: session.Command, Bind: true, Usage: "kaiju.game.audio_mix{music=0, sound=1, master=1} attenuates live game audio only. Optional linear levels 0..1. Use {reset=true} to clear diagnostic attenuation."})
		s.Capabilities = append(s.Capabilities, "game.ui", "game.hud")
		s.Operations = append(s.Operations, session.Operation{Name: "game.hud", Effect: session.Read, Bind: true, Usage: "kaiju.game.hud{minContrast=4.5,margin=0} checks settled native UI labels including Go-built HUDs. Returns passed, checked, failures and warnings. Contrast is a layout estimate, not a pixel comparison. Optional margin uses window pixels."})
		s.Operations = append(s.Operations, session.Operation{Name: "game.ui", Effect: session.Read, Bind: true, Usage: "kaiju.game.ui{asset='screenID',path='root/button',after=0} lists loaded .kui screens, focus, window-space centers and completed Go actions after a sequence. Optional instance, limit."})
	}
	s.Capabilities = append(s.Capabilities, "game.inspect_entity", "game.assert_entity", "game.assert_visible")
	s.Operations = append(s.Operations, entityDiagnosticOperations...)
	if build.Debug {
		d.schemas = components.Registry(go_binding.CompiledSchemas)
		s.Capabilities = append(s.Capabilities, components.Capability)
		s.Operations = append(s.Operations, components.Operations()...)
	}
	return s
}

type batch struct {
	ctx         context.Context
	d           *driver
	recording   []event
	pausedAt    *simulationStatus
	checkpoints map[string]checkpoint
	imageBytes  int
}

func (*batch) Commit() error { return nil }

func dispatch[T any](ctx context.Context, h *engine.Host, apply func(chan T)) (T, error) {
	ch := make(chan T, 1)
	h.RunOnMainThread(func() {
		if ctx.Err() == nil {
			apply(ch)
		}
	})
	select {
	case v := <-ch:
		return v, nil
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}

func (b *batch) execute(name string, a session.Args) (any, error) {
	h := b.d.host
	data, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	switch name {
	case "capture.targets":
		targets := session.Args{}
		for _, target := range []string{"game", "window"} {
			keys := []string{"target", "settle"}
			targets[target] = session.Args{"target": target, "ready": true, "fields": keys, "types": mcp.CaptureFieldTypes(keys)}
		}
		if raw, ok := a["target"]; ok {
			key, _ := raw.(string)
			if targets[key] == nil {
				return nil, errors.New("choose game or window")
			}
			return targets[key], nil
		}
		return targets, nil
	case "game.inspect_entity", "game.assert_entity", "game.assert_visible":
		return b.entityDiagnostic(name, data)
	case "game.audio", "game.audio_mix":
		if build.Ai_driver {
			return b.inspectAudio(name, data)
		}
	case "render.settings", "render.configure", "render.reset", "render.capabilities", "render.profile", "render.regression":
		return b.render(name, a)
	case "game.hud":
		if build.Ai_driver {
			return b.inspectHUD(data)
		}
	case "game.ui":
		if build.Ai_driver {
			return b.inspectUI(data)
		}
	case components.List, components.Describe:
		// The compiled registry is fixed at package initialization. Reading
		// its metadata doesn't need a frame or access to live entities.
		if b.d.schemas != nil {
			return components.Inspect(name, a, b.d.schemas)
		}
	case "game.state":
		return dispatch(b.ctx, h, func(ch chan stateResponse) { (&stateCommand{reply: ch}).apply(b.d) })
	case "game.actions":
		return dispatch(b.ctx, h, func(ch chan session.Args) {
			_, frame, _ := h.SimulationState()
			states := session.Args{}
			if h.Input != nil {
				for _, name := range h.Input.Names() {
					states[name] = h.Input.State(name)
				}
			}
			ch <- session.Args{"configured": h.Input != nil, "frame": frame, "actions": states}
		})
	case "game.check_resolutions":
		return b.checkResolutions(data)
	case "game.checkpoint":
		return b.checkpoint(data)
	case "game.pause", "game.resume":
		status, err := dispatch(b.ctx, h, func(ch chan simulationStatus) {
			h.SetSimulationPaused(name == "game.pause")
			ch <- simulationState(h)
		})
		b.pausedAt = nil
		if err == nil && status.Paused {
			b.pausedAt = &status
		}
		return status, err
	case "game.step":
		var req struct{ Frames int }
		if err = json.Unmarshal(data, &req); err != nil {
			return nil, err
		}
		if req.Frames < 1 || req.Frames > 1800 {
			return nil, errors.New("frames must be between 1 and 1800")
		}
		return dispatch(b.ctx, h, func(ch chan simulationStatus) {
			stepFrames(b.ctx, h, req.Frames, func() { ch <- simulationState(h) })
		})
	case "game.list":
		return b.entities(data)
	case "game.query2d":
		q, err := shapequery.Parse(data, true)
		if err != nil {
			return nil, err
		}
		return dispatch(b.ctx, h, func(ch chan shapequery.Result) {
			if q.Pointer {
				ch <- shapequery.Matches(shapes.Pointer(h, q.Tolerance))
			} else {
				ch <- shapequery.Matches(q.Run(shapes.Instances(h)))
			}
		})
	case "game.tile", "game.tiles":
		return b.inspectTiles(h, name, data)
	case "game.body2d", "game.physics2d", "game.ray2d":
		return b.inspectPhysics2D(h, name, data)
	case "game.entity", "game.timeline", "game.play", "game.pause_timeline", "game.seek":
		id, _ := a["id"].(string)
		var seek struct{ Time *float64 }
		if name == "game.seek" {
			if err := json.Unmarshal(data, &seek); err != nil || seek.Time == nil {
				return nil, errors.New("game.seek requires time in seconds")
			}
		}
		type lookup struct {
			data session.Args
			err  error
		}
		kind, _ := a["kind"].(string)
		result, err := dispatch(b.ctx, h, func(ch chan lookup) {
			v, err := playbackOperation(h, id, name, seek.Time, kind)
			ch <- lookup{v, err}
		})
		if err != nil {
			return nil, err
		}
		return result.data, result.err
	case "game.input":
		var req inputRequest
		if err = json.Unmarshal(data, &req); err != nil {
			return nil, err
		}
		if invalid := validateInput(&req); invalid != nil {
			return nil, invalid
		}
		if len(req.Actions) > 512 || req.SettleFrames > 300 {
			return nil, errors.New("input batch too large")
		}
		total := 0
		for _, act := range req.Actions {
			if act.Frames > 1800 || act.HoldFrames > 1800 {
				return nil, errors.New("frame limit exceeded")
			}
			total += len(act.Text) + max(0, act.Frames) + max(0, act.HoldFrames)
		}
		if total > 4096 {
			return nil, errors.New("input batch too large")
		}
		r, err := dispatch(b.ctx, h, func(ch chan inputResult) { (&inputCommand{ctx: b.ctx, req: &req, reply: ch}).apply(b.d) })
		if r.reqErr != nil {
			return nil, r.reqErr
		}
		return session.Args{"frame": r.frame, "actions": r.actionsRun, "warnings": r.warnings}, err
	case "game.resize":
		var req resizeRequest
		if err = json.Unmarshal(data, &req); err != nil {
			return nil, err
		}
		if invalid := validateResize(&req); invalid != nil {
			return nil, invalid
		}
		if req.SettleFrames > 300 {
			return nil, errors.New("settle_frames must be at most 300")
		}
		r, err := dispatch(b.ctx, h, func(ch chan resizeResult) {
			(&resizeCommand{width: req.Width, height: req.Height, settle: req.SettleFrames, reply: ch}).apply(b.d)
		})
		return session.Args{"frame": r.frame, "width": r.fbW, "height": r.fbH}, err
	case "game.quit":
		return dispatch(b.ctx, h, func(ch chan bool) { ch <- true; h.RunAfterFrames(3, h.Close) })
	}
	return nil, fmt.Errorf("operation %q unavailable in game", name)
}

// Capture waits for presentation instead of sleeping or guessing GPU timing.
func Capture(ctx context.Context, h *engine.Host, a session.Args) (mcp.Result, error) {
	var opts struct {
		Settle int
		Target string
	}
	data, e := json.Marshal(a)
	if e != nil {
		return mcp.Result{}, e
	}
	if err := json.Unmarshal(data, &opts); err != nil {
		return mcp.Result{}, err
	}
	if opts.Settle < 0 || opts.Settle > 300 {
		return mcp.Result{}, errors.New("settle must be between 0 and 300 frames")
	}
	if opts.Target != "" && opts.Target != "window" && opts.Target != "game" && opts.Target != "editor" {
		return mcp.Result{}, errors.New("unknown capture target")
	}
	type shot struct {
		pixels        []byte
		width, height int
		frame         engine.FrameId
		camera        *cameraState
		err           error
	}
	r, err := dispatch(ctx, h, func(ch chan shot) {
		h.RunAfterFrames(opts.Settle, func() {
			h.RunAfterRender(func(device *rendering.GPUDevice, frame engine.RenderFrame) {
				if ctx.Err() != nil {
					return
				}
				pixels, w, height, err := readDevicePixels(device)
				ch <- shot{pixels, w, height, frame.ID, describeCamera(h.PrimaryCamera()), err}
			})
		})
	})
	if err != nil {
		return mcp.Result{}, err
	}
	if r.err != nil {
		return mcp.Result{}, r.err
	}
	png, err := encodePNG(r.pixels, r.width, r.height)
	meta := session.Args{"width": r.width, "height": r.height, "frame": r.frame}
	if opts.Target == "game" {
		meta["camera"] = r.camera
	}
	return mcp.Result{PNG: png, Data: meta}, err
}
