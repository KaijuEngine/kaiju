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
	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

const studioPreviewAsset = "__kaiju_studio_preview.material"

type studioShot struct {
	Camera   *lighting.CameraProgram `json:",omitempty"`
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
	source := studioFrameSource{doc: d, studio: w.studio, state: draft.previewState(), revision: ms.Revision(draft.State)}
	return source.render(ctx, a, nil)
}

// One program per study. The mesh pose and shadow options stay fixed
// between states, only the runtime response inputs change.
type studioFrameSource struct {
	camera   *lighting.CameraProgram
	doc      *Document
	studio   materialSession
	state    ms.State
	revision string
	cooked   []byte
}

func (s *studioFrameSource) render(ctx context.Context, a Args, inputs map[string]matrix.Float) (mcp.Result, error) {
	d, studio, state := s.doc, s.studio, s.state
	var empty mcp.Result
	if d.Files == nil {
		return empty, errors.New("material preview requires a project")
	}
	mesh := studio.mesh
	if v, ok := a["mesh"].(string); ok {
		mesh = v
	}
	key, err := studioMesh(d, mesh)
	if err != nil {
		return empty, err
	}
	f, err := studioFrame(a, ms.Revision(state))
	if err != nil {
		return empty, err
	}
	f.Mesh = mesh
	if mesh == "" {
		f.Mesh = "sphere"
	}
	if err := configureStudioFrame(d, &f, a, studio); err != nil {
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
	if s.cooked == nil {
		state, s.camera, err = authoring.StudioPreview(ctx, state)
		if err != nil {
			return empty, err
		}
		state.Skinned = f.Palette != nil
		state.Shadows = f.Lighting.Enabled && !materials.IsBlended(state.Blend)
		s.cooked, err = cookMaterial(ctx, d, state)
		if err != nil {
			return empty, err
		}
	}
	req := studioRequest(d.Files.Root.Name(), s.cooked, &studioReplay{Frame: f, Inputs: inputs}, frames)
	req.Studio.Camera = s.camera
	req.Settle = settle
	applyTextureOverride(ctx, &req)
	result, err := runProduction(ctx, req)
	if err != nil {
		return empty, err
	}
	meta := result.Data.(Args)
	f.describe(meta)
	meta["target"], meta["revision"], meta["mesh"] = "studio", s.revision, key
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
	return renderStudioSheet(ctx, a, len(shots), func(i int, opts Args) (mcp.Result, error) {
		shot, ok := shots[i].(Args)
		if !ok {
			return empty, fmt.Errorf("expected a table for studio shot %d", i+1)
		}
		for k, v := range shot {
			switch k {
			case "variation", "rig", "mesh", "exposure", "revision", "time", "overdraw", "pose", "shadows", "ground":
				opts[k] = v
			default:
				return empty, fmt.Errorf("unexpected studio shot option %q", k)
			}
		}
		return w.captureStudio(ctx, opts)
	})
}

func renderStudioSheet(ctx context.Context, a Args, count int, render func(int, Args) (mcp.Result, error)) (mcp.Result, error) {
	return renderContactSheet(ctx, "studio", a, count, 0, render)
}

// Compare the second half of a paired sheet against the corresponding
// sample from the first half. Single sequences use the first cell.
func renderContactSheet(ctx context.Context, target string, a Args, count, pairs int, render func(int, Args) (mcp.Result, error)) (mcp.Result, error) {
	return assembleSheet(ctx, target, a, count, pairs, func(i int, cell *image.RGBA) (Args, error) {
		opts := maps.Clone(a)
		delete(opts, "shots")
		delete(opts, "columns")
		opts["width"], opts["height"] = cell.Rect.Dx(), cell.Rect.Dy()
		r, err := render(i, opts)
		if err != nil {
			return nil, err
		}
		img, err := png.Decode(bytes.NewReader(r.PNG))
		if err != nil {
			return nil, err
		}
		draw.Draw(cell, cell.Rect, img, image.Point{}, draw.Src)
		frame := r.Data.(Args)
		frame["variation"] = opts["variation"]
		return frame, nil
	})
}

// Render directly into each subimage. Its stride spans the entire sheet.
func renderRGBASheet(ctx context.Context, target string, a Args, count int, render func(int, *image.RGBA) (Args, error)) (mcp.Result, error) {
	return assembleSheet(ctx, target, a, count, 0, render)
}

func assembleSheet(ctx context.Context, target string, a Args, count, pairs int, render func(int, *image.RGBA) (Args, error)) (mcp.Result, error) {
	var empty mcp.Result
	cols := int(matrix.Ceil(matrix.Sqrt(float64(count))))
	if a["columns"] != nil {
		if err := readNumber(a["columns"], &cols); err != nil || cols < 1 || cols > count {
			return empty, errors.New("expected 1..shot count columns")
		}
	}
	rows := (count + cols - 1) / cols
	width, height := cols*384, rows*384
	for key, dst := range map[string]*int{"width": &width, "height": &height} {
		if a[key] != nil {
			if err := readNumber(a[key], dst); err != nil {
				return empty, err
			}
		}
	}
	if width > 4096 || height > 4096 || width < 64*cols || height < 64*rows {
		return empty, fmt.Errorf("%s sheet requires at least 64 pixels per cell and at most 4096 per side", target)
	}
	cw, ch := width/cols, height/rows

	sheet := image.NewRGBA(image.Rect(0, 0, width, height))
	cells := make([]*image.RGBA, count)
	frames := make([]Args, count)
	for i := range count {
		if err := ctx.Err(); err != nil {
			return empty, err
		}
		rect := image.Rect(0, 0, cw, ch).Add(image.Pt(i%cols*cw, i/cols*ch))

		cell := sheet.SubImage(rect).(*image.RGBA)
		frame, err := render(i, cell)
		if err != nil {
			return empty, fmt.Errorf("%s shot %d: %w", target, i+1, err)
		}
		cells[i] = cell
		baseIndex := 0
		if pairs > 0 {
			baseIndex = i % pairs
		}
		delete(frame, "profile")
		frame["rmse"] = imageError(cells[baseIndex], cell)
		frames[i] = frame
	}
	comparison := "Normalized RGBA RMS against the first cell, including background"
	if pairs > 0 {
		comparison = "Normalized RGBA RMS against the corresponding baseline pose, including background"
	}
	return encodeSheet(ctx, sheet, Args{"target": target, "renderer": frames[0]["renderer"], "width": width, "height": height, "rows": rows, "columns": cols, "frames": frames, "comparison": comparison})
}
