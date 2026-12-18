package editor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"reflect"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/rendering"
)

// Called on the editor thread.
func (l *liveAdapter) cameraPreviewStatus() (session.Args, error) {
	ed := l.ed
	if ed.currentWorkspace == nil || (ed.currentWorkspace.ID() != "stage" && ed.currentWorkspace.ID() != "lighting") {
		return nil, errors.New("open Stage or Lighting to inspect the camera preview")
	}
	s := ed.stageView.CameraPreviewStatus()
	meta := session.Args{"stage": ed.stageView.Manager().StageId(), "source": s.Source, "pinned": s.Pinned, "mainCount": s.MainCount, "width": s.Width, "height": s.Height}
	if s.Entity != "" {
		meta["entity"], meta["name"] = s.Entity, s.Name
	}
	return meta, nil
}

func (l *liveAdapter) captureCameraPreview(ctx context.Context, a session.Args) (mcp.Result, error) {
	settle := 3
	for key, value := range a {
		switch key {
		case "target":
		case "settle":
			raw, err := json.Marshal(value)
			if err != nil || json.Unmarshal(raw, &settle) != nil || settle < 0 || settle > 300 {
				return mcp.Result{}, errors.New("settle must be an integer from 0 to 300")
			}
		default:
			return mcp.Result{}, errors.New("camera_preview reads the Stage or Lighting inset. Set dimensions with viewport.camera first")
		}
	}
	check := func() (any, error) {
		meta, err := l.cameraPreviewStatus()
		if err == nil && l.ed.stageView.CameraPreviewRenderView() == nil {
			return nil, errors.New("pin a preview with viewport.camera or select a Stage camera first")
		}
		return meta, err
	}
	before, err := l.main(ctx, check)
	if err != nil {
		return mcp.Result{}, err
	}
	img, err := authoring.CapturePreviewView(ctx, l.ed.host, settle, func() *rendering.RenderView {
		return l.ed.stageView.CameraPreviewRenderView()
	})
	if err != nil {
		return mcp.Result{}, err
	}
	after, err := l.main(ctx, check)
	if err != nil {
		return mcp.Result{}, err
	}
	meta := before.(session.Args)
	if !reflect.DeepEqual(before, after) || meta["width"] != img.Bounds().Dx() || meta["height"] != img.Bounds().Dy() {
		return mcp.Result{}, errors.New("camera preview changed during capture, retry")
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return mcp.Result{}, err
	}
	meta["target"] = "camera_preview"
	return mcp.Result{Data: meta, PNG: buf.Bytes()}, ctx.Err()
}
