package material_workspace

import (
	"fmt"
	"slices"
	"strings"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

type paintSetup struct {
	layer         string
	resolution    int
	origin, tiles [2]int
}

func setupFor(m ms.PaintMask) paintSetup {
	p := paintSetup{m.Layer, m.Resolution, m.Origin, m.Tiles}
	if p.resolution == 0 {
		p.resolution = ms.DefaultMaskResolution
	}
	if p.tiles == [2]int{} {
		p.tiles = [2]int{1, 1}
	}
	return p
}

type paintJob struct{ layer string }

type paintUVCheck struct {
	setup     paintSetup
	uv        []matrix.Vec2
	indices   []uint32
	atlas     *ms.UVAtlas
	unitTile  bool
	available bool
	warnings  []string
}

// Inspect once when entering the brush for a new mesh. The procedural
// sphere, capsule and bottle each have one contiguous chart.
func (p *studioPreview) checkUV() paintUVCheck {
	if p.paintUV != nil {
		return *p.paintUV
	}
	if p.shape == nil {
		return paintUVCheck{warnings: []string{"Choose a preview mesh first."}}
	}
	if p.meshID == "sphere" || p.meshID == "capsule" || p.meshID == "bottle" {
		return paintUVCheck{available: true, unitTile: true, uv: []matrix.Vec2{{0, 0}, {0, 1}, {1, 0}, {1, 1}}, indices: []uint32{0, 1, 2, 1, 2, 3}}
	}
	key := p.shape.Key()
	vertices, indices, builtin := rendering.BuiltInMeshData(key)
	if !builtin && p.ed != nil {
		if p.meshID == "selected" {
			stage := p.ed.StageView().Manager()
			if stage.HasSelection() && stage.LastSelected().StageData.Mesh == p.shape {
				key = stage.LastSelected().StageData.Description.Mesh
			}
		}
		if src, err := kaiju_mesh.ReadMesh(key, p.ed.Host()); err == nil {
			vertices, indices = src.Verts, src.Indexes
		}
	}
	uv := make([]matrix.Vec2, len(vertices))
	for i, v := range vertices {
		uv[i] = v.UV0
	}
	atlas, warnings := ms.BuildUVAtlas(uv, indices)
	p.paintUV = &paintUVCheck{available: atlas != nil, warnings: warnings, atlas: atlas, setup: setupFor(ms.PaintMask{}), uv: uv, indices: slices.Clone(indices)}
	return *p.paintUV
}

func (info *paintUVCheck) prepare(mask ms.PaintMask) {
	// The three procedural shapes occupy exactly [0,1]². Their edges are
	// aligned at every resolution, even on an offset multi-tile grid. Keep
	// the chart lookup small while rasterizing the actual brush at full size.
	if info.unitTile {
		mask.Resolution = 128
	}
	setup := setupFor(mask)
	setup.layer = ""
	if info.setup == setup {
		return
	}
	info.atlas, info.warnings = ms.BuildMaskUVAtlas(info.uv, info.indices, mask)
	info.available, info.setup = info.atlas != nil, setup
}

// Fit the integer UV range of indexed geometry. Ignore unused vertices and
// cap resolution to the largest power of two that fits the texture budget.
func (info paintUVCheck) fit(mask ms.PaintMask) (ms.PaintMask, error) {
	low, high := [2]int{4097, 4097}, [2]int{-4097, -4097}
	for _, i := range info.indices {
		if uint64(i) >= uint64(len(info.uv)) {
			return mask, fmt.Errorf("invalid mesh UV indices")
		}
		for k, v := range info.uv[i] {
			if !(v >= -4096 && v <= 4096+ms.MaxMaskPages*ms.MaxMaskDimension/128) {
				return mask, fmt.Errorf("mesh UVs exceed the supported tile range")
			}
			low[k] = min(low[k], int(matrix.Floor(v)))
			high[k] = max(high[k], int(matrix.Ceil(v)))
		}
	}
	if len(info.indices) == 0 {
		return mask, fmt.Errorf("choose a mesh with UVs")
	}
	mask.Origin = low
	mask.Tiles = [2]int{max(1, high[0]-low[0]), max(1, high[1]-low[1])}
	mask.Resolution = setupFor(mask).resolution
	for mask.Resolution > 128 {
		if _, _, err := mask.Dimensions(); err == nil {
			break
		}
		mask.Resolution /= 2
	}
	_, _, err := mask.Dimensions()
	return mask, err
}

// High-resolution chart construction, stroke replay, PNG encoding and graph
// validation run on a snapshot. Only the history transaction runs on the UI.
func (w *Workspace) commitPaint(mask ms.PaintMask, samples []ms.ProbeResult, brush ms.Stroke, pressure []matrix.Float) {
	x := &w.exploration
	if x.busy {
		w.status(w.messages().Label("editor.material.controls.waitForThePreviousBrushStroke", "Wait for the previous brush stroke."))
		return
	}
	// Inspector handlers can outlive a refresh and change their local stroke
	// list. The worker owns its list; point and pressure slices are immutable.
	mask.Strokes = slices.Clone(mask.Strokes)
	x.busy = true
	job := &paintJob{mask.Layer}
	x.paintJob = job
	painter := x.painter
	x.painter = ms.MaskPainter{}
	snapshot, revision, shape, host := w.state.Clone(), ms.Revision(w.state), w.preview.shape, w.Host
	var check paintUVCheck
	if len(samples) > 0 {
		check = w.preview.checkUV()
		// Move the mutable clip cache to the worker. A second job can never
		// share it, even when the first one has been cancelled.
		w.preview.paintUV = nil
	}
	w.status(w.messages().Label("editor.material.controls.preparingPaintedMask", "Preparing painted mask…"))
	go func() {
		var err error
		if len(samples) > 0 {
			check.prepare(mask)
			if !check.available {
				err = fmt.Errorf("choose a usable UV grid. %s", strings.Join(check.warnings, " "))
			} else {
				strokes := pressureStrokes(samples, brush, check.atlas, pressure)
				if len(strokes) == 0 {
					err = fmt.Errorf("no visible UVs in this grid. Try Fit to mesh")
				} else {
					mask.Strokes = append(mask.Strokes, strokes...)
				}
			}
		}
		if err == nil {
			err = painter.SetMask(&snapshot, mask)
		}
		host.RunOnMainThread(func() {
			if x.paintJob != job {
				return
			}
			x.busy, x.paintJob = false, nil
			if !w.active || w.inspector != "explore" || x.tool != "Paint" || x.layer != job.layer || w.preview.shape != shape || ms.Revision(w.state) != revision {
				w.status(w.messages().Label("editor.panel.surfaceChangedRepeatTheGesture", "Surface changed. Repeat the gesture."))
				return
			}
			if len(samples) > 0 {
				w.preview.paintUV = &check
			}
			if err != nil {
				w.report(err)
				w.refresh()
				return
			}
			if len(samples) > 0 {
				x.stroke = len(mask.Strokes) - 1
			}
			x.painter = painter
			if w.edit(func(s *ms.State) error { *s = snapshot; return nil }) {
				x.paint = setupFor(mask)
				w.status(w.messages().Label("editor.material.controls.updatedMaskOn", "Updated mask on ") + mask.Layer)
			}
		})
	}()
}
