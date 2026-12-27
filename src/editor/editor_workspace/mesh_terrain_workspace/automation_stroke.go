package mesh_terrain_workspace

import (
	"errors"
	"fmt"

	"kaijuengine.com/editor/automation"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func pointerRay(p automation.TerrainPointer, c *cameras.TurntableCamera, size matrix.Vec2) (geometry.Ray, error) {
	if !(p.DT >= 0) || matrix.IsInf(p.DT, 0) || p.Pressure != nil && !(*p.Pressure >= 0 && *p.Pressure <= 1) {
		return geometry.Ray{}, errors.New("use a nonnegative elapsed time and pressure from zero to one")
	}
	if p.Screen != nil {
		if p.Direction != nil || p.Origin != nil || len(p.Screen) != 2 || !(p.Screen[0] >= 0 && p.Screen[0] < size[0] && p.Screen[1] >= 0 && p.Screen[1] < size[1]) {
			return geometry.Ray{}, errors.New("use a pixel inside the terrain preview without a ray")
		}
		return cameras.ViewportRay(c, matrix.Vec2{p.Screen[0], size[1] - p.Screen[1]}, size), nil
	}
	origin, err := pointVector(p.Origin)
	if err != nil {
		return geometry.Ray{}, err
	}
	direction, err := pointVector(p.Direction)
	if err != nil || direction.LengthSquared() < 1e-18 || matrix.IsInf(float64(direction.LengthSquared()), 0) {
		return geometry.Ray{}, errors.New("provide a nonzero ray direction")
	}
	return geometry.Ray{Origin: origin, Direction: direction.Normal()}, nil
}

// A scripted drag uses the same picking, pressure, interpolation and stamp
// code as mouse and pen input. Scratch pickers track each deformation without
// uploading intermediate frames or modifying the artist's active document.
func (w *Workspace) previewStroke(samples []automation.TerrainPointer) error {
	if err := w.canChangeTerrain(); err != nil {
		return err
	}
	op := w.op
	if !(mt.IsBrush(op.Tool) && op.Tool != "attribute" || op.Tool == "split" && op.Radius > 0) || op.Mode == "lasso" || op.ColorUtility() {
		return errors.New("select a sculpt, paint or split brush first")
	}
	if len(samples) == 0 || len(samples) > 4096 {
		return errors.New("provide 1 to 4096 brush samples")
	}
	c, err := w.terrainCamera()
	if err != nil {
		return err
	}
	width, height := w.view.view.Target().Size()
	size := matrix.Vec2{matrix.Float(width), matrix.Float(height)}
	s := w.session.Clone()
	tmp := &Workspace{session: s, op: op.CloneSettings()}
	v := &tmp.view
	v.w, v.camera = tmp, w.view.camera
	if region := w.view.activeRegion(); region != nil {
		v.region = &workspaceRegion{bounds: region.bounds, section: region.section, document: region.document}
	}
	if f := w.view.frozen; op.Brush.FreezeTarget && f != nil && f.session == w.session && f.tool == op.Tool {
		// Frozen targets are read-only for the entire gesture.
		v.frozen = f
	} else if op.Brush.FreezeTarget {
		v.frozen = &frozenBrush{session: s, tool: op.Tool}
		if err := v.frozen.picker.sync(&s.Mesh); err != nil {
			return err
		}
	}
	var last geometry.Ray
	var picked uint64
	for i, p := range samples {
		ray, err := pointerRay(p, c, size)
		if err != nil {
			return fmt.Errorf("sample %d: %w", i+1, err)
		}
		moved := last != ray
		last = ray
		ray, moved = v.filterBrushRay(ray, moved)
		if i == 0 || picked != s.Revision {
			mesh := op.PaintPreview(s.Mesh)
			if v.region != nil {
				v.region.sync(s)
				mesh = v.region.mesh
			}
			if err := v.picker.sync(&mesh); err != nil {
				return err
			}
			if v.region != nil {
				v.picker.sourceFaces = v.region.faces
			}
			picked = s.Revision
		}
		hit, ok := v.pickBrush(ray, op)
		hit, ok = v.dragHit(ray, hit, ok, p.Shift)
		if i == 0 {
			if !ok {
				return errors.New("first stroke sample missed the surface")
			}
			v.beginBrush(hit, ray)
		} else if !ok || oneClickPaint(op) && !p.Shift || !v.drag.nextStamp(op.Brush, moved, p.DT) {
			continue
		}
		pressure := matrix.Float(1)
		if p.Pressure != nil {
			pressure = matrix.Clamp(*p.Pressure, .001, 1)
		}
		if err := v.stampBrush(hit, ray, p.Shift, p.Ctrl, pressure); err != nil {
			return fmt.Errorf("sample %d: %w", i+1, err)
		}
		if v.drag.stamps > 4096 {
			return errors.New("split the drag into strokes of at most 4096 stamps")
		}
	}
	if v.drag.stamps == 0 {
		return errors.New("stroke did not produce any stamps")
	}
	s.EndStroke()
	return w.PreviewTerrain(s)
}
