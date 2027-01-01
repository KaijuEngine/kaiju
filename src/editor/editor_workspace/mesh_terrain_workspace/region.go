package mesh_terrain_workspace

import (
	"errors"
	"fmt"
	"kaijuengine.com/localization"
	"strconv"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
)

// One viewport-local region, never serialized into terrain or Stage. A
// preview trial can have the same revision as its source, so key both.
type workspaceRegion struct {
	bounds   *matrix.Vec3MinMax
	section  *int
	document string
	source   *mt.Session
	revision uint64
	mesh     mt.Mesh
	faces    []int
	extent   matrix.Vec3MinMax
	span     *matrix.Vec3
}

func regionExtent(m *mt.Mesh) matrix.Vec3MinMax {
	b := matrix.NewVec3MinMax()
	for _, p := range m.Positions {
		b.Min = matrix.Vec3Min(b.Min, p)
		b.Max = matrix.Vec3Max(b.Max, p)
	}
	return b
}

func (r *workspaceRegion) includes(p matrix.Vec3) bool {
	b := &r.extent
	if r.bounds != nil {
		b = r.bounds
	}
	return matrix.Vec3Min(p, b.Min) == b.Min && matrix.Vec3Max(p, b.Max) == b.Max
}

func (r *workspaceRegion) sync(s *mt.Session) {
	if r.source == s && r.revision == s.Revision {
		return
	}
	r.mesh, r.faces = mt.RegionPreview(&s.Mesh, r.bounds, r.section)
	r.extent = regionExtent(&r.mesh)
	r.span = nil
	r.source, r.revision = s, s.Revision
}

// Adaptive brush size and stamp spacing must follow the full source,
// matching replay, even when the viewport shows a single cell.
func (r *workspaceRegion) sourceSpan() matrix.Vec3 {
	if r.span == nil {
		b := regionExtent(&r.source.Mesh)
		size := b.Max.Subtract(b.Min)
		r.span = &size
	}
	return *r.span
}

func (v *terrainViewport) regionAllowed() bool {
	op := &v.w.op
	// A crop seam is not a real topology boundary. These tools need the
	// entire source or an independently frozen or isolated target.
	return op.Tool != "inspect" && !op.Brush.FreezeTarget && !op.Brush.Isolate && !op.SnapBoundary
}

func (v *terrainViewport) activeRegion() *workspaceRegion {
	if v.region == nil || !v.regionAllowed() {
		return nil
	}
	return v.region
}

func (v *terrainViewport) syncRegion(s *mt.Session) *workspaceRegion {
	if v.region != nil && v.region.document != v.w.session.Doc.ID {
		v.region = nil
	}
	v.w.show("regionStatus", v.region != nil, "hint")
	r := v.activeRegion()
	if r != nil {
		r.sync(s)
		v.w.label("regionStatus", v.w.messages().FormatLabel("editor.terrain.report.area", "Region · {n} of {total} faces · edits keep full reach", localization.Args{"n": len(r.faces), "total": len(s.Mesh.Indices) / 3}))
	} else if v.region != nil {
		v.region.source, v.region.mesh, v.region.faces = nil, mt.Mesh{}, nil
		v.w.label("regionStatus", v.w.messages().Label("editor.terrain.regionPausedForThisTool", "Region paused for this tool"))
	}
	return r
}

func (v *terrainViewport) parseRegion(raw any) (*workspaceRegion, error) {
	fields, ok := raw.(map[string]any)
	if !ok || len(fields) == 0 {
		return nil, errors.New("region requires min and max, section, or clear=true")
	}
	if len(fields) == 1 && fields["clear"] == true {
		return nil, nil
	}
	r := &workspaceRegion{document: v.w.session.Doc.ID}
	for k, x := range fields {
		switch k {
		case "min", "max":
			if r.bounds == nil {
				r.bounds = &matrix.Vec3MinMax{}
			}
			p := &r.bounds.Min
			if k == "max" {
				p = &r.bounds.Max
			}
			if err := viewNumbers(k, x, &p[0], &p[1], &p[2]); err != nil {
				return nil, err
			}
		case "section":
			id, err := strconv.ParseFloat(fmt.Sprint(x), 64)
			if err != nil || !(id >= 0 && id <= mt.MaxTriangles) || float64(int(id)) != id {
				return nil, errors.New("enter a nonnegative authored section ID")
			}
			n := int(id)
			r.section = &n
		default:
			return nil, fmt.Errorf("unknown region option %q", k)
		}
	}
	if b := r.bounds; b != nil && (fields["min"] == nil || fields["max"] == nil || matrix.Vec3Min(b.Min, b.Max) != b.Min) {
		return nil, errors.New("provide ordered terrain-local min and max bounds")
	}
	r.sync(v.w.previewSession())
	if len(r.faces) == 0 {
		return nil, errors.New("no terrain faces intersect this region")
	}
	return r, nil
}

func (w *Workspace) regionControl(action string) error {
	args := map[string]any{}
	switch action {
	case "near":
		radius, err := strconv.ParseFloat(w.el("regionRadius").UI.ToInput().Text(), 32)
		if err != nil || !(radius > 0 && radius <= 1e9) {
			return errors.New("enter a positive region half-size")
		}
		center := w.view.camera.LookAtPoint()
		half := matrix.Vec3One().Scale(matrix.Float(radius))
		args["min"], args["max"] = center.Subtract(half), center.Add(half)
	case "stage":
		b, err := w.stageSelectionBounds()
		if err != nil {
			return err
		}
		args["min"], args["max"] = b.Min, b.Max
	case "section":
		args["section"] = w.el("regionSection").UI.ToInput().Text()
	case "clear":
		args["clear"] = true
	default:
		return errors.New("choose a preview region")
	}
	_, err := w.setTerrainView(map[string]any{"region": args, "frame": len(w.previewSession().Mesh.Indices) > 0})
	return err
}
