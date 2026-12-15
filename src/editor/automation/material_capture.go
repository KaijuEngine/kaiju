package automation

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"maps"

	"kaijuengine.com/automation/mcp"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

const studioPreviewAsset = "__kaiju_studio_preview.material"

type studioShot struct {
	Material []byte
	Sky      rendering.SkyEnvironment
	Time     *matrix.Float
	Replay   *studioReplay
}

func studioMesh(d *Document, mesh string) (string, error) {
	switch mesh {
	case "", "sphere":
		return string(rendering.PrimitiveMeshSphere), nil
	case "cube":
		return string(rendering.PrimitiveMeshTexturableCube), nil
	case "plane":
		return string(rendering.PrimitiveMeshPlane), nil
	case "capsule":
		return string(rendering.PrimitiveMeshCapsule), nil
	case "bottle":
		return "bottle", nil
	}
	if d.Cache != nil {
		if cc, err := d.Cache.Read(kaiju_mesh.ParseMeshRef(mesh).Asset); err == nil && !cc.Missing && cc.Config.Type == "Mesh" {
			return mesh, nil
		}
	}
	return "", errors.New("choose sphere, cube, plane, capsule, bottle or a project mesh ID")
}

// Use the production renderer on an isolated stage. The shader asset travels
// through the worker's stdin and never enters the project's content index.
func (w *workspace) captureStudio(ctx context.Context, a Args) (mcp.Result, error) {
	if a["shots"] != nil {
		return w.studioSheet(ctx, a)
	}
	var empty mcp.Result
	for k := range a {
		switch k {
		case "target", "variation", "mesh", "width", "height", "eye", "lookAt", "frames", "settle", "rig", "exposure", "revision", "time", "overdraw", "pose", "shadows", "ground":
		default:
			return empty, fmt.Errorf("unsupported studio capture option %q", k)
		}
	}
	draft := w.studio.preview
	if a["variation"] != nil {
		key, _ := a["variation"].(string)
		var ok bool
		if draft, ok = w.studio.variants[key]; !ok {
			return empty, fmt.Errorf("unknown material variation %q", key)
		}
	}
	if draft.State.Doc.Version == 0 {
		return empty, errors.New("use material.preview first or specify a material variation")
	}
	if err := materialRevision(a, draft); err != nil {
		return empty, err
	}
	d, err := w.a.Snapshot(ctx)
	if err != nil {
		return empty, err
	}
	if d.Files == nil {
		return empty, errors.New("material preview requires a project")
	}
	mesh := w.studio.mesh
	if v, ok := a["mesh"].(string); ok {
		mesh = v
	}
	key, err := studioMesh(d, mesh)
	if err != nil {
		return empty, err
	}
	state := draft.previewState()
	f, err := studioFrame(a, ms.Revision(state))
	if err != nil {
		return empty, err
	}
	f.Mesh = mesh
	if mesh == "" {
		f.Mesh = "sphere"
	}
	if err := configureStudioFrame(d, &f, a, w.studio); err != nil {
		return empty, err
	}
	frames, settle := 1, 12
	for k, dst := range map[string]*int{"frames": &frames, "settle": &settle} {
		if a[k] != nil {
			if err := readNumber(a[k], dst); err != nil {
				return empty, err
			}
		}
	}
	if frames < 1 || frames > 240 || settle < 0 || settle > 240 {
		return empty, errors.New("expected 1..240 frames and 0..240 settle frames")
	}
	if a["overdraw"] != nil {
		on, ok := a["overdraw"].(bool)
		if !ok {
			return empty, errors.New("overdraw must be true or false")
		}
		if on {
			result, err := RunStudioJob(ctx, d.Files.Root.Name(), state, StudioJob{Frame: f, Coverage: true})
			if err != nil {
				return empty, err
			}
			f.describe(result.Statistics)
			result.Statistics["target"], result.Statistics["revision"], result.Statistics["mesh"] = "studio", f.Revision, f.Mesh
			return encodeSheet(ctx, result.Image, result.Statistics)
		}
	}
	state.Skinned = f.Palette != nil
	state.Shadows = f.Lighting.Enabled && state.Blend != "transparent"
	raw, err := cookMaterial(ctx, d, state)
	if err != nil {
		return empty, err
	}
	req := studioRequest(d.Files.Root.Name(), raw, &studioReplay{Frame: f}, frames)
	req.Settle = settle
	result, err := runProduction(ctx, req)
	if err != nil {
		return empty, err
	}
	meta := result.Data.(Args)
	f.describe(meta)
	meta["target"], meta["revision"], meta["mesh"] = "studio", ms.Revision(draft.State), key
	rig, _ := a["rig"].(string)
	if rig == "" {
		rig = "studio"
	}
	meta["rig"], meta["exposure"], meta["time"] = rig, f.Sky.Exposure, f.Time
	return result, nil
}

// Compare alternatives without publishing a variation to the active preview.
// Each cell uses the same camera framing unless the caller changes the mesh.
func (w *workspace) studioSheet(ctx context.Context, a Args) (mcp.Result, error) {
	var empty mcp.Result
	shots, ok := a["shots"].([]any)
	if !ok || len(shots) < 1 || len(shots) > 8 {
		return empty, errors.New("provide 1..8 studio shots")
	}
	cols := int(matrix.Ceil(matrix.Sqrt(float64(len(shots)))))
	if a["columns"] != nil {
		if err := readNumber(a["columns"], &cols); err != nil || cols < 1 || cols > len(shots) {
			return empty, errors.New("expected 1..shot count columns")
		}
	}
	rows := (len(shots) + cols - 1) / cols
	width, height := cols*384, rows*384
	for key, dst := range map[string]*int{"width": &width, "height": &height} {
		if a[key] != nil {
			if err := readNumber(a[key], dst); err != nil {
				return empty, err
			}
		}
	}
	if width > 4096 || height > 4096 || width < 64*cols || height < 64*rows {
		return empty, errors.New("studio sheet requires at least 64 pixels per cell and at most 4096 per side")
	}
	base := maps.Clone(a)
	delete(base, "shots")
	delete(base, "columns")
	cw, ch := width/cols, height/rows
	base["width"], base["height"] = cw, ch
	sheet := image.NewRGBA(image.Rect(0, 0, width, height))
	var first *image.RGBA
	frames := make([]Args, len(shots))
	for i, raw := range shots {
		if err := ctx.Err(); err != nil {
			return empty, err
		}
		shot, ok := raw.(Args)
		if !ok {
			return empty, fmt.Errorf("expected a table for studio shot %d", i+1)
		}
		opts := maps.Clone(base)
		for k, v := range shot {
			switch k {
			case "variation", "rig", "mesh", "exposure", "revision", "time", "overdraw", "pose", "shadows", "ground":
				opts[k] = v
			default:
				return empty, fmt.Errorf("unexpected studio shot option %q", k)
			}
		}
		r, err := w.captureStudio(ctx, opts)
		if err != nil {
			return empty, fmt.Errorf("studio shot %d: %w", i+1, err)
		}
		img, err := png.Decode(bytes.NewReader(r.PNG))
		if err != nil {
			return empty, err
		}
		rect := image.Rect(0, 0, cw, ch).Add(image.Pt(i%cols*cw, i/cols*ch))
		draw.Draw(sheet, rect, img, image.Point{}, draw.Src)
		cell := sheet.SubImage(rect).(*image.RGBA)
		if i == 0 {
			first = cell
		}
		frame := r.Data.(Args)
		delete(frame, "profile")
		frame["variation"], frame["rmse"] = opts["variation"], imageError(first, cell)
		frames[i] = frame
	}
	return encodeSheet(ctx, sheet, Args{"target": "studio", "renderer": "Vulkan", "width": width, "height": height, "rows": rows, "columns": cols, "frames": frames, "comparison": "Normalized RGBA RMS against the first cell, including background"})
}
