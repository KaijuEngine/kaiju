// Copyright (c) 2015-present Brent Farris. MIT License.
package mesh_terrain

import (
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"strings"

	"kaijuengine.com/matrix"
)

// Foliage describes a species scattered on the evaluated mesh. Density is
// candidates per square unit of surface, before the mask and spacing tests.
type Foliage struct {
	Name        string       `json:"name"`
	Mesh        string       `json:"mesh"`
	Material    string       `json:"material,omitempty"`
	Mask        string       `json:"mask,omitempty"`
	Density     matrix.Float `json:"density"`
	Spacing     matrix.Float `json:"spacing,omitempty"`
	MinSlope    matrix.Float `json:"minSlope,omitempty"`
	MaxSlope    matrix.Float `json:"maxSlope,omitempty"`
	MinHeight   matrix.Float `json:"minHeight,omitempty"`
	MaxHeight   matrix.Float `json:"maxHeight,omitempty"`
	MinScale    matrix.Float `json:"minScale,omitempty"`
	MaxScale    matrix.Float `json:"maxScale,omitempty"`
	Offset      matrix.Float `json:"offset,omitempty"`
	Seed        int          `json:"seed,omitempty"`
	AlignNormal bool         `json:"alignNormal,omitempty"`
	RandomYaw   bool         `json:"randomYaw,omitempty"`
	Hidden      bool         `json:"hidden,omitempty"`
	Pins        []FoliagePin `json:"pins,omitempty"`
	NextPin     uint64       `json:"nextPin,omitempty"`
}

// Placement is in the same local space as the source mesh. Species indexes
// Document.Foliage, including hidden entries. Rotation is Euler degrees.
type Placement struct {
	Species   int         `json:"species"`
	Candidate uint64      `json:"candidate"` // stable per species while triangle order is unchanged
	Position  matrix.Vec3 `json:"position"`
	Rotation  matrix.Vec3 `json:"rotation"`
	Scale     matrix.Vec3 `json:"scale"`
}

func (f Foliage) defaults() Foliage {
	if f.MaxSlope == 0 {
		f.MaxSlope = 90
	}
	if f.MinHeight == 0 && f.MaxHeight == 0 {
		f.MinHeight, f.MaxHeight = -matrix.FloatMax, matrix.FloatMax
	}
	if f.MinScale == 0 {
		f.MinScale = 1
	}
	if f.MaxScale == 0 {
		f.MaxScale = f.MinScale
	}
	return f
}

func ValidateFoliage(species []Foliage) error {
	if len(species) > 128 {
		return fmt.Errorf("terrain supports up to 128 foliage species")
	}
	for i, s := range species {
		if err := s.validatePins(); err != nil {
			return fmt.Errorf("foliage %d: %w", i, err)
		}
		f := s.defaults()
		for _, v := range []matrix.Float{f.Density, f.Spacing, f.MinSlope, f.MaxSlope,
			f.MinHeight, f.MaxHeight, f.MinScale, f.MaxScale, f.Offset} {
			if !validNumber(v) {
				return fmt.Errorf("foliage %d has a non-finite setting", i)
			}
		}
		switch {
		case strings.TrimSpace(f.Mesh) == "":
			return fmt.Errorf("foliage %d needs a mesh asset ID", i)
		case f.Density < 0 || f.Spacing < 0:
			return fmt.Errorf("foliage %d density and spacing must be nonnegative", i)
		case f.MinSlope < 0 || f.MaxSlope > 180 || f.MinSlope > f.MaxSlope:
			return fmt.Errorf("foliage %d needs an ordered slope range in 0..180 degrees", i)
		case f.MinHeight > f.MaxHeight || f.MinScale <= 0 || f.MinScale > f.MaxScale:
			return fmt.Errorf("foliage %d needs ordered height and positive scale ranges", i)
		}
	}
	return nil
}

// Scatter samples triangles independently so painting or sculpting in one
// region doesn't move unrelated candidates elsewhere on the same topology.
func Scatter(m *Mesh, species []Foliage) ([]Placement, error) {
	if len(species) == 0 {
		return nil, nil
	}
	if err := ValidateFoliage(species); err != nil {
		return nil, err
	}
	if err := ValidateMesh(m); err != nil {
		return nil, err
	}
	var result []Placement
	remaining := 1_000_000
	for i, s := range species {
		if s.Hidden {
			continue
		}
		f := s.defaults()
		// Distinct mesh assets shouldn't coincide even with the same seed.
		hash := fnv.New64a()
		hash.Write([]byte(f.Mesh))
		seed := hash.Sum64() ^ uint64(f.Seed)
		grid := make(foliageGrid)
		overrides := make(map[uint64]bool, len(f.Pins))
		for _, pin := range f.Pins {
			pos, normal, ok := pin.sample(m)
			if !ok {
				continue
			}
			overrides[pin.Candidate] = !pin.Hidden
			if pin.Hidden {
				continue
			}
			pos.AddAssign(normal.Scale(f.Offset))
			if !validVector(pos) || len(result) >= 100_000 {
				return nil, fmt.Errorf("foliage pin outside placement limits")
			}
			if f.Spacing > 0 {
				grid.insert(pos, f.Spacing)
			}
			result = append(result, f.place(i, pos, normal, seed, pin.Candidate))
		}
		if f.Density == 0 {
			continue
		}
		var mask []matrix.Float
		if f.Mask != "" {
			// The layer supplying this channel may be hidden.
			var ok bool
			if mask, ok = m.Weights[f.Mask]; !ok {
				continue
			}
		}
		// Compare the face normal with up in cosine space. Avoid an acos
		// per triangle and include the exact boundary at 90 degrees.
		low := matrix.Cos(matrix.Deg2Rad(f.MaxSlope)) - matrix.FloatEpsilon
		high := matrix.Cos(matrix.Deg2Rad(f.MinSlope)) + matrix.FloatEpsilon
		for t := 0; t < len(m.Indices); t += 3 {
			a, b, c := m.Indices[t], m.Indices[t+1], m.Indices[t+2]
			if mask != nil && max(mask[a], mask[b], mask[c]) <= 0 {
				continue
			}
			p, q, r := m.Positions[a], m.Positions[b], m.Positions[c]
			if min(p.Y(), q.Y(), r.Y()) > f.MaxHeight || max(p.Y(), q.Y(), r.Y()) < f.MinHeight {
				continue
			}
			u, v := q.Subtract(p), r.Subtract(p)
			n := u.Cross(v)
			twiceArea := n.Length()
			if twiceArea == 0 {
				continue
			}
			n = n.Shrink(twiceArea)
			if n.Y() < low || n.Y() > high {
				continue
			}
			rng := rand.New(rand.NewPCG(seed, uint64(t/3)))
			expected := twiceArea * 0.5 * f.Density
			if matrix.IsNaN(expected) || expected > matrix.Float(remaining) {
				return nil, fmt.Errorf("foliage exceeds one million candidates, reduce density")
			}
			count := int(expected)
			if matrix.Float(rng.Float32()) < expected-matrix.Float(count) {
				count++
			}
			remaining -= count
			for j := range count {
				// Always consume the same random values, even on rejection.
				x, y := matrix.Float(rng.Float32()), matrix.Float(rng.Float32())
				chance := matrix.Float(rng.Float32())
				candidate := uint64(t/3)<<20 | uint64(j)
				pinned, overridden := overrides[candidate]
				if pinned {
					continue
				}
				if x+y > 1 {
					x, y = 1-x, 1-y
				}
				if mask != nil && chance >= mask[a]*(1-x-y)+mask[b]*x+mask[c]*y {
					continue
				}
				pos := p.Add(u.Scale(x)).Add(v.Scale(y))
				if pos.Y() < f.MinHeight || pos.Y() > f.MaxHeight {
					continue
				}
				pos.AddAssign(n.Scale(f.Offset))
				if !validVector(pos) {
					return nil, fmt.Errorf("foliage %d offset exceeds coordinate range", i)
				}
				if f.Spacing > 0 && !grid.insert(pos, f.Spacing) {
					continue
				}
				// Exclusions still reserve their place in the spacing pass.
				// Otherwise the next nearby candidate refills the erased spot.
				if overridden {
					continue
				}
				if len(result) >= 100_000 {
					return nil, fmt.Errorf("foliage exceeds 100000 placements, increase spacing or reduce density")
				}
				result = append(result, f.place(i, pos, n, seed, candidate))
			}
		}
	}
	return result, nil
}

func (f Foliage) place(species int, pos, normal matrix.Vec3, seed, candidate uint64) Placement {
	rng := rand.New(rand.NewPCG(candidate, seed))
	yaw, scale := matrix.Float(rng.Float32()), matrix.Float(rng.Float32())
	rotation := matrix.Vec3Zero()
	if f.RandomYaw {
		rotation[1] = yaw * 360
	}
	if f.AlignNormal {
		align := matrix.QuatAngleBetween(matrix.Vec3Up(), normal)
		rotation = align.Multiply(matrix.QuaternionFromEuler(rotation)).ToEuler()
	}
	return Placement{
		Species: species, Candidate: candidate, Position: pos, Rotation: rotation,
		Scale: matrix.NewVec3XYZ(f.MinScale + scale*(f.MaxScale-f.MinScale)),
	}
}

// A 3D grid permits separate foliage on stacked surfaces and across seams
// while limiting distance tests to the 27 adjacent cells of this species.
type foliageGrid map[[3]int][]matrix.Vec3

func (g foliageGrid) insert(pos matrix.Vec3, spacing matrix.Float) bool {
	var key [3]int
	for axis, x := range pos {
		key[axis] = int(matrix.Floor(x / spacing))
	}
	for x := -1; x <= 1; x++ {
		for y := -1; y <= 1; y++ {
			for z := -1; z <= 1; z++ {
				for _, other := range g[[3]int{key[0] + x, key[1] + y, key[2] + z}] {
					if pos.SquareDistance(other) < spacing*spacing {
						return false
					}
				}
			}
		}
	}
	g[key] = append(g[key], pos)
	return true
}
