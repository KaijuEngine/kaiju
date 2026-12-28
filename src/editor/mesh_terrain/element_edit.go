// Copyright (c) 2015-present Brent Farris. MIT License.

package mesh_terrain

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"kaijuengine.com/matrix"
)

// ElementEdit snapshots one-based input IDs. Selection gestures, including
// walks along edges and section boundaries, resolve to these IDs at authoring
// time. Replay never depends on a camera, BVH, pointer, or current selection.
type ElementEdit struct {
	Vertices []int        `json:"vertices,omitempty"`
	Faces    []int        `json:"faces,omitempty"`
	Groups   []int        `json:"groups,omitempty"` // one-based section IDs from Mesh Inspector
	Action   string       `json:"action,omitempty"`
	Geometry bool         `json:"geometry,omitempty"`
	Pivot    *matrix.Vec3 `json:"pivot,omitempty"`
	Amount   matrix.Float `json:"amount,omitempty"`
}

func (e ElementEdit) check(tool string, n, f int) error {
	if IsSectionEdit(tool) {
		return e.checkSectionSelection(tool, f)
	}
	if len(e.Groups) != 0 {
		return errors.New("group IDs require Merge or Resection")
	}
	if (tool != "transform" && !IsPaintTool(tool)) || len(e.Vertices)+len(e.Faces) == 0 {
		return errors.New("selection requires transform or paint with vertex or face IDs")
	}
	if IsPaintTool(tool) && (e.Action != "" || e.Pivot != nil || e.Amount != 0) {
		return errors.New("paint selection accepts only vertex and face IDs")
	}
	if !validNumber(e.Amount) || e.Pivot != nil && !validVector(*e.Pivot) {
		return errors.New("invalid selection amount or pivot")
	}
	switch e.Action {
	case "", "transform", "offset", "delete":
	case "disconnect", "extrude", "inset", "outset", "clean":
		if len(e.Faces) == 0 || len(e.Vertices) > 0 {
			return errors.New("choose only faces or groups for this action")
		}
	default:
		return fmt.Errorf("unknown selection action %q", e.Action)
	}
	check := func(kind string, ids []int, limit int) error {
		if len(ids) > limit {
			return fmt.Errorf("too many %s IDs", kind)
		}
		seen := make(map[int]bool, len(ids))
		for _, id := range ids {
			if id < 1 || id > limit || seen[id] {
				return fmt.Errorf("invalid or repeated %s ID %d (1 to %d)", kind, id, limit)
			}
			seen[id] = true
		}
		return nil
	}
	if err := check("vertex", e.Vertices, n); err != nil {
		return err
	}
	return check("face", e.Faces, f)
}

// ElementFrame uses the selected vertices' mean normal for local up and
// projects the most stable horizontal axis onto the tangent plane.
func (e ElementEdit) ElementFrame(m *Mesh) (vertices []int, pivot matrix.Vec3, axes [3]matrix.Vec3, err error) {
	if err = e.check("transform", len(m.Positions), len(m.Indices)/3); err != nil {
		return
	}
	selected := map[int]bool{}
	for _, i := range e.Vertices {
		selected[i-1] = true
	}
	for _, f := range e.Faces {
		for _, i := range m.Indices[(f-1)*3 : f*3] {
			selected[int(i)] = true
		}
	}
	vertices = slices.Sorted(maps.Keys(selected))
	var up matrix.Vec3
	for _, i := range vertices {
		pivot.AddAssign(m.Positions[i])
		if e.Geometry && i < len(m.Normals) {
			up.AddAssign(m.Normals[i])
		}
	}
	pivot = pivot.Shrink(matrix.Float(len(vertices)))
	if e.Pivot != nil {
		pivot = *e.Pivot
	}
	if up.LengthSquared() < 1e-10 {
		up = matrix.Vec3Up()
	}
	axes[1] = up.Normal()
	axes[2] = matrix.Vec3Right().Cross(axes[1])
	if axes[2].LengthSquared() < 1e-6 {
		axes[2] = axes[1].Cross(matrix.Vec3Forward())
	}
	axes[2] = axes[2].Normal()
	axes[0] = axes[1].Cross(axes[2])
	return
}

func (e ElementEdit) apply(m *Mesh, op Operation) error {
	vertices, center, axes, err := e.ElementFrame(m)
	if err != nil {
		return err
	}
	if e.Action == "offset" || e.Action == "" || e.Action == "transform" {
		scale := op.Scale
		if scale == (matrix.Vec3{}) {
			scale = matrix.Vec3One()
		}
		if scale[0]*scale[1]*scale[2] == 0 {
			return errors.New("selection scale must be nonzero")
		}
		q := matrix.QuaternionFromEuler(op.Rotation)
		for _, i := range vertices {
			if e.Action == "offset" {
				m.Positions[i].AddAssign(m.Normals[i].Scale(e.Amount))
				continue
			}
			p := m.Positions[i].Subtract(center)
			local := matrix.Vec3{p.Dot(axes[0]), p.Dot(axes[1]), p.Dot(axes[2])}
			local = q.MultiplyVec3(local.Multiply(scale)).Add(op.Delta)
			p = center
			for k, d := range local {
				p.AddAssign(axes[k].Scale(d))
			}
			m.Positions[i] = p
		}
		return nil
	}
	faces := map[int]bool{}
	for _, id := range e.Faces {
		faces[id-1] = true
	}
	if e.Action == "delete" && len(e.Vertices) > 0 {
		vs := map[uint32]bool{}
		for _, v := range e.Vertices {
			vs[uint32(v-1)] = true
		}
		for k, v := range m.Indices {
			if vs[v] {
				faces[k/3] = true
			}
		}
	}
	if e.Action == "clean" || e.Action == "delete" {
		var loop []uint32
		section := 0
		if e.Action == "clean" {
			part := Mesh{Positions: m.Positions}
			for _, id := range e.Faces {
				part.Indices = append(part.Indices, m.Indices[3*(id-1):3*id]...)
			}
			edges := borderEdges(&part)
			if len(edges) < 3 {
				return errors.New("clean requires an open face patch")
			}
			loops, err := nearestBorders(&part, edges, center, 1)
			if err != nil || len(loops[0]) != len(edges) {
				return errors.New("clean requires a single boundary loop")
			}
			loop = loops[0]
			// nearestBorders returns a hole winding, opposite the selected patch.
			slices.Reverse(loop)
			// Normalize the cyclic start before clipping so equal-distance
			// border ties cannot change triangle IDs between replays.
			k := slices.Index(loop, slices.Min(loop))
			loop = append(slices.Clone(loop[k:]), loop[:k]...)
			if len(m.Sections) > 0 {
				section = m.Sections[e.Faces[0]-1]
			}
		}
		indices := make([]uint32, 0, len(m.Indices))
		sections := make([]int, 0, len(m.Sections))
		for f := range len(m.Indices) / 3 {
			if faces[f] {
				continue
			}
			indices = append(indices, m.Indices[3*f:3*f+3]...)
			if len(m.Sections) > 0 {
				sections = append(sections, m.Sections[f])
			}
		}
		m.Indices = indices
		hasSections := len(m.Sections) > 0
		m.Sections = sections
		if len(loop) > 0 {
			if err := fillLoop(m, loop); err != nil {
				return err
			}
			for i := len(sections); i < len(m.Sections); i++ {
				m.Sections[i] = section
			}
			if !hasSections {
				m.Sections = nil
			}
		}
		out := compactMesh(m, m.Indices)
		out.Sections = m.Sections
		*m = out
		return nil
	}
	// Duplicate boundary vertices only. The selected patch keeps all internal
	// connectivity. Skirts connect the old rim to the displaced cap.
	part := Mesh{Positions: m.Positions}
	for _, id := range e.Faces {
		part.Indices = append(part.Indices, m.Indices[3*(id-1):3*id]...)
	}
	edges := borderEdges(&part)
	if len(edges) == 0 {
		return errors.New("choose a patch with an open border")
	}
	if e.Action != "disconnect" && (e.Amount == 0 || len(m.Indices)/3+len(edges)*2 > MaxTriangles) {
		return errors.New("provide a nonzero amount within the triangle budget")
	}
	if (e.Action == "inset" || e.Action == "outset") && (e.Amount <= 0 || e.Amount >= 1) {
		return errors.New("inset and outset use a fraction between 0 and 1")
	}
	remap := map[uint32]uint32{}
	shared := map[uint32]bool{}
	if e.Action == "disconnect" {
		for k, v := range m.Indices {
			if !faces[k/3] {
				shared[v] = true
			}
		}
	}
	for _, edge := range edges {
		for _, v := range []uint32{edge.a, edge.b} {
			if e.Action == "disconnect" && !shared[v] {
				continue
			}
			if _, ok := remap[v]; ok {
				continue
			}
			remap[v] = uint32(len(m.Positions))
			if err := (InputEdit{Kind: "duplicateVertex", Index: int(v) + 1}).apply(m); err != nil {
				return err
			}
		}
	}
	for _, id := range e.Faces {
		tri := m.Indices[(id-1)*3 : id*3]
		for j, i := range tri {
			if v, ok := remap[i]; ok {
				tri[j] = v
			}
		}
	}
	if e.Action == "disconnect" {
		if len(remap) == 0 {
			return errors.New("selection is already disconnected")
		}
		return nil
	}
	for _, i := range vertices {
		if v, ok := remap[uint32(i)]; ok {
			i = int(v)
		}
		switch e.Action {
		case "extrude":
			m.Positions[i].AddAssign(m.Normals[i].Scale(e.Amount))
		case "inset":
			m.Positions[i] = center.Add(m.Positions[i].Subtract(center).Scale(1 - e.Amount))
		case "outset":
			m.Positions[i] = center.Add(m.Positions[i].Subtract(center).Scale(1 + e.Amount))
		}
	}
	skirt := make([]uint32, 0, len(edges)*6)
	for _, edge := range edges {
		a, b := edge.a, edge.b
		skirt = append(skirt, a, b, remap[b], a, remap[b], remap[a])
	}
	appendFaces(m, skirt)
	return nil
}
