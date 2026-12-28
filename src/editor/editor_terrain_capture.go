package editor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/png"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	terrain "kaijuengine.com/editor/editor_workspace/mesh_terrain_workspace"
	"kaijuengine.com/rendering"
)

func terrainCaptureSettle(a session.Args) (int, error) {
	settle := 3
	for key, v := range a {
		switch key {
		case "target":
		case "settle":
			raw, err := json.Marshal(v)
			if v == nil || err != nil || json.Unmarshal(raw, &settle) != nil || settle < 0 || settle > 300 {
				return 0, errors.New("settle must be an integer from 0 to 300")
			}
		default:
			return 0, errors.New("terrain reads the active Mesh Terrain preview at its visible size and supports only settle")
		}
	}
	return settle, nil
}

// Read the workspace target directly, independently of the editor UI. Never
// fall back to the Stage view if the artist closes the tab during a capture.
func (l *liveAdapter) captureTerrain(ctx context.Context, a session.Args) (mcp.Result, error) {
	var zero mcp.Result
	settle, err := terrainCaptureSettle(a)
	if err != nil {
		return zero, err
	}
	check := func() (any, error) {
		w, ok := l.ed.currentWorkspace.(*terrain.Workspace)
		if !ok {
			return nil, errors.New("open the Terrain tab first")
		}
		return w.TerrainCaptureFrame()
	}
	before, err := l.main(ctx, check)
	if err != nil {
		return zero, err
	}
	frame := before.(terrain.TerrainFrame)
	img, err := authoring.CapturePreviewView(ctx, l.ed.host, settle, func() *rendering.RenderView { return frame.View })
	if err != nil {
		return zero, err
	}
	after, err := l.main(ctx, check)
	if err != nil {
		return zero, err
	}
	if before != after {
		return zero, errors.New("Mesh Terrain preview changed during capture, retry")
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return zero, err
	}
	return mcp.Result{Data: session.Args{"target": "terrain", "width": img.Bounds().Dx(), "height": img.Bounds().Dy(), "mode": frame.Mode, "trial": frame.Trial}, PNG: buf.Bytes()}, ctx.Err()
}
