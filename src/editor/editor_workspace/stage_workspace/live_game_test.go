package stage_workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/navpreview"
	"kaijuengine.com/engine/navdebug"
	nav "kaijuengine.com/engine/systems/navigation"
	camera "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"kaijuengine.com/matrix"
)

func TestNavigationPreviewBridge(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	n := liveNavigation{enabled: true, send: make(chan liveNavigationPatch, 1)}
	opts := navdebug.DefaultOptions()
	opts.Heightfield = true
	opts.Compact = true
	state := navpreview.State{Options: opts, Start: &nav.Position{1, 0, 2}, Goal: &nav.Position{3, 0, 2}}
	n.sync(state)
	state.Options.Nodes = true
	n.sync(state)
	n.sync(state)
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	frames := make(chan gameFrame)
	done := make(chan struct{})
	cleared := false
	call := func(ctx context.Context, name string, raw json.RawMessage) (mcp.Result, error) {
		switch name {
		case "execute":
			var args struct {
				Script string
				Params map[string]any
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return mcp.Result{}, err
			}
			if args.Script != "return kaiju.game.nav_overlay(kaiju.params())" {
				t.Errorf("unexpected script %q", args.Script)
			}
			if args.Params["visible"] == false {
				cleared = true
				return mcp.Result{}, nil
			}
			if args.Params["nodes"] != true || args.Params["start"] == nil || args.Params["goal"] == nil || args.Params["heightfield"] != nil || args.Params["compact"] != nil {
				t.Errorf("wrong Play options %v", args.Params)
			}
			return mcp.Result{}, nil
		case "inspect":
			return mcp.Result{Data: map[string]any{"result": map[string]any{"visible": true, "primitives": 42, "probe": map[string]string{"status": "ready"}}}}, nil
		case "capture":
			return mcp.Result{PNG: b.Bytes()}, nil
		}
		return mcp.Result{}, errors.New("invalid call")
	}
	go func() { defer close(done); streamGame(ctx, call, frames, n.send) }()
	select {
	case frame := <-frames:
		if frame.err != nil || frame.liveStats == nil || frame.liveStats.Primitives != 42 || frame.navigation != "ready · 0/0 · 0 dirty" {
			t.Errorf("preview %+v", frame)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	cancel()
	<-done
	if !cleared {
		t.Fatal("preview left the game overlay enabled")
	}
}

func TestSnapshotCameraPose(t *testing.T) {
	for _, pos := range []matrix.Vec3{{0, 25, 17}, {1, 2, -3}, {-2, 0, 0}, {0, 5, 0}} {
		c := liveCamera{Position: pos, Width: 22.4, Height: 16.2, Near: -1, Far: 250, Orthographic: true}
		cfg, rot, err := c.settings()
		if err != nil || cfg.Type != camera.CameraTypeOrthographic || cfg.Width != 22.4 || cfg.NearPlane != -1 || cfg.IsMainCamera {
			t.Fatal(cfg, err)
		}
		model := matrix.Mat4Identity()
		model.Rotate(rot)
		if got := model.Forward(); got.Subtract(pos.Normal()).Length() > .0001 {
			t.Fatalf("pose %v rotation %v forward %v", pos, rot, got)
		}
	}
	c := liveCamera{Position: matrix.Vec3{0, 0, 1}, Width: 800, Height: 600, Near: .1, Far: 100}
	c.Projection.Perspective(matrix.Deg2Rad(72), 800.0/600, .1, 100)
	cfg, _, err := c.settings()
	if err != nil || matrix.Abs(cfg.FOV-72) > .001 {
		t.Fatal(cfg, err)
	}
	c.Position = c.LookAt
	if _, _, err := c.settings(); err == nil {
		t.Fatal("accepted empty direction")
	}
}

func TestLiveFrame(t *testing.T) {
	var b bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2048, 1024))
	for y := range 4 {
		for x := range 4 {
			img.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	r := mcp.Result{PNG: b.Bytes(), Data: map[string]any{"frame": 7, "camera": map[string]any{"width": 4}}}
	f, err := decodeGameFrame(r)
	if err != nil || f.Frame != 7 || f.Camera == nil || f.Camera.Width != 4 || f.width != 2048 || f.height != 1024 || f.rgba.Bounds().Dx() != liveEdge || f.rgba.Bounds().Dy() != liveEdge/2 || f.rgba.RGBAAt(0, 0).R != 255 {
		t.Fatal(f, err)
	}
	if _, err = decodeGameFrame(mcp.Result{}); err == nil {
		t.Fatal("accepted missing PNG")
	}
	for _, wh := range [][2]int{{1280, 720}, {960, 720}, {360, 800}} {
		a := stageWorkspaceUIBounds{10, 20, 500, 300}
		v := liveBounds(a, wh[0], wh[1], 1.5, matrix.Vec2{})
		if v.width <= 0 || v.height <= 0 || v.left+v.width > 510 || v.top+v.height > 320 || matrix.Abs(v.width/v.height-float32(wh[0])/float32(wh[1])) > .001 {
			t.Fatal(v)
		}
		for _, corner := range []matrix.Vec2{{290, 180}, {190, 220}} {
			v = liveBounds(a, wh[0], wh[1], 1.5, corner)
			if v.width <= 0 || v.height <= 0 || (v.left+v.width > float32(corner.X())-17.99 && v.top+v.height > float32(corner.Y())-17.99) {
				t.Fatalf("live image %+v overlaps camera inset at %v", v, corner)
			}
		}
	}
}
func TestPreviewLifecycle(t *testing.T) {
	var w StageWorkspace
	called := make(chan struct{})
	done := make(chan struct{})
	w.WaitForLiveGame("job", func() (mcp.Handler, error) {
		return func(ctx context.Context, name string, raw json.RawMessage) (mcp.Result, error) {
			defer close(done)
			if name != "capture" || string(raw) != `{"target":"game"}` {
				t.Errorf("unexpected call %s %s", name, raw)
			}
			close(called)
			<-ctx.Done()
			return mcp.Result{}, ctx.Err()
		}, nil
	})
	w.UpdateLiveGame()
	select {
	case <-called:
	case <-time.After(time.Second):
		t.Fatal("no capture")
	}
	w.StopLiveGame()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("capture still running")
	}
	if w.LiveGameStatus()["state"] != "off" || w.HasLiveCamera() {
		t.Fatal(w.LiveGameStatus())
	}
	w.WaitForLiveGame("lost", func() (mcp.Handler, error) { return nil, errors.New("game exited") })
	w.UpdateLiveGame()
	if w.LiveGameStatus()["state"] != "disconnected" || w.LiveGameStatus()["error"] != "game exited" {
		t.Fatal(w.LiveGameStatus())
	}
}
