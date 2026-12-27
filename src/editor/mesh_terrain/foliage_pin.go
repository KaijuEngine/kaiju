// Copyright (c) 2015-present Brent Farris. MIT License.
package mesh_terrain

import (
	"errors"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// Scatter uses 23 triangle bits and 20 sample bits. Keep both scatter and
// manual identifiers exactly representable through Lua's numeric interface.
const firstManualPlant uint64 = 1 << 44

// FoliagePin fixes a placement to a triangle or suppresses a generated
// candidate. Corner IDs let it follow sculpting while the topology is stable.
type FoliagePin struct {
	LastAnchor matrix.Vec3 `json:"lastAnchor,omitzero"`
	HasAnchor  bool        `json:"hasAnchor,omitempty"`
	Suppressed bool        `json:"suppressed,omitempty"` // Last selective reapply failed one or more filter checks.
	Candidate  uint64      `json:"candidate"`
	Hidden     bool        `json:"hidden,omitempty"`
	Face       int         `json:"face"`
	Corners    [3]uint32   `json:"corners"`
	Weights    matrix.Vec3 `json:"weights"`
}

func cloneFoliage(in []Foliage) []Foliage {
	out := slices.Clone(in)
	for i := range out {
		out[i].Pins = slices.Clone(out[i].Pins)
		out[i].Overrides = cloneTransforms(in[i].Overrides)
	}
	return out
}

func (f Foliage) validatePins() error {
	if len(f.Pins) > 100_000 || f.NextPin >= firstManualPlant {
		return errors.New("too many manual foliage edits")
	}
	seen := make(map[uint64]bool, len(f.Pins))
	for _, pin := range f.Pins {
		if seen[pin.Candidate] || pin.Candidate >= firstManualPlant+f.NextPin {
			return errors.New("invalid or duplicate foliage pin ID")
		}
		seen[pin.Candidate] = true
		w := pin.Weights
		if pin.Face < 0 || pin.Face >= MaxTriangles || !validVector(w) || !validVector(pin.LastAnchor) || min(w[0], w[1], w[2]) < 0 || matrix.Abs(w[0]+w[1]+w[2]-1) > 1e-5 {
			return errors.New("invalid foliage pin anchor")
		}
	}
	return nil
}

// Manual distinguishes a planted instance from a procedural override.
func (pin FoliagePin) Manual() bool { return pin.Candidate >= firstManualPlant }

// Anchor reports the surface point before species offset, even for hidden
// plants. Topology edits can detach a pin without deleting its saved anchor.
func (pin FoliagePin) Anchor(m *Mesh) (matrix.Vec3, bool) {
	if m == nil || pin.Face < 0 || pin.Face >= len(m.Indices)/3 {
		return matrix.Vec3{}, false
	}
	p, _, attached := pin.sample(m)
	return p, attached
}

func (pin FoliagePin) sample(m *Mesh) (matrix.Vec3, matrix.Vec3, bool) {
	t := pin.Face * 3
	if t+3 > len(m.Indices) || pin.Corners != [3]uint32(m.Indices[t:t+3]) {
		// A hidden topology layer can restore this face on the next replay.
		return matrix.Vec3{}, matrix.Vec3{}, false
	}
	a, b, c := m.Positions[pin.Corners[0]], m.Positions[pin.Corners[1]], m.Positions[pin.Corners[2]]
	n := b.Subtract(a).Cross(c.Subtract(a))
	if n.LengthSquared() == 0 {
		return matrix.Vec3{}, matrix.Vec3{}, false
	}
	return a.Scale(pin.Weights[0]).Add(b.Scale(pin.Weights[1])).Add(c.Scale(pin.Weights[2])), n.Normal(), true
}

// Snap each plant to the nearest point on the edited surface in 3D, so a
// translated group can cross slopes or wrap onto a cliff. Share one tree
// across the group, visiting nearer nodes first to tighten the search.
func nearestPin(m *Mesh, tree *tinybvh.BVH, target matrix.Vec3, id uint64) (FoliagePin, error) {
	best := matrix.Float(matrix.FloatMax)
	pin := FoliagePin{Candidate: id, Face: -1}
	distance := func(node uint32) matrix.Float {
		box := tree.NodeAt(node)
		return target.SquareDistance(matrix.Vec3Min(box.Max, matrix.Vec3Max(target, box.Min)))
	}
	var visit func(uint32)
	visit = func(node uint32) {
		n := tree.NodeAt(node)
		if n.Count == 0 {
			l, r := n.LeftFirst, n.LeftFirst+1
			d, e := distance(l), distance(r)
			if d > e {
				l, r = r, l
				d, e = e, d
			}
			if d < best {
				visit(l)
			}
			if e < best {
				visit(r)
			}
			return
		}
		for k := range n.Count {
			face := int(tree.PrimitiveAt(n.LeftFirst + k))
			ids := [3]uint32(m.Indices[3*face : 3*face+3])
			a, b, c := m.Positions[ids[0]], m.Positions[ids[1]], m.Positions[ids[2]]
			u, v, p := b.Subtract(a), c.Subtract(a), target.Subtract(a)
			normal := u.Cross(v)
			area := normal.LengthSquared()
			if area == 0 {
				continue
			}
			x, y := p.Cross(v).Dot(normal)/area, u.Cross(p).Dot(normal)/area
			consider := func(w matrix.Vec3) {
				d := target.SquareDistance(a.Scale(w[0]).Add(b.Scale(w[1])).Add(c.Scale(w[2])))
				if d < best {
					best = d
					pin.Face, pin.Corners, pin.Weights = face, ids, w
				}
			}
			if x >= 0 && y >= 0 && 1-x-y >= 0 {
				consider(matrix.Vec3{1 - x - y, x, y})
				continue
			}
			for i, from := range ids {
				j := (i + 1) % 3
				edge := m.Positions[ids[j]].Subtract(m.Positions[from])
				t := matrix.Clamp(target.Subtract(m.Positions[from]).Dot(edge)/edge.LengthSquared(), 0, 1)
				var weights matrix.Vec3
				weights[i], weights[j] = 1-t, t
				consider(weights)
			}
		}
	}
	if tree.NodeCount() > 0 {
		visit(0)
	}
	if pin.Face < 0 {
		return pin, errors.New("no surface for plant")
	}
	return pin, nil
}
