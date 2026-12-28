package mesh_terrain

import (
	"errors"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// Keep the last attached location, including intervening sculpting. The
// surface may later return if an artist disables the topology modifier.
func (s *Session) rememberDetached(before *Mesh) {
	cloned := false
	for i, f := range s.Doc.Foliage {
		for j, pin := range f.Pins {
			if _, ok := pin.Anchor(&s.Mesh); ok {
				continue
			}
			p, ok := pin.Anchor(before)
			if !ok {
				continue
			}
			if !cloned {
				s.Doc.Foliage = cloneFoliage(s.Doc.Foliage)
				cloned = true
			}
			pin.HasAnchor, pin.LastAnchor = true, p
			s.Doc.Foliage[i].Pins[j] = pin
		}
	}
}

// InvalidFoliageCandidates includes detached planted instances that have
// no visible placement, plus individual offsets that lift plants clear of
// the mesh. Species surface offsets are intentional and remain in effect.
func (s *Session) InvalidFoliageCandidates(index int) []uint64 {
	ids := []uint64{}
	if index < 0 || index >= len(s.Doc.Foliage) {
		return ids
	}
	f := s.Doc.Foliage[index]
	invalid := map[uint64]bool{}
	for _, pin := range f.Pins {
		if _, ok := pin.Anchor(&s.Mesh); !ok && !pin.Hidden && !pin.Suppressed {
			ids = append(ids, pin.Candidate)
			invalid[pin.Candidate] = true
		}
	}
	if len(f.Overrides) == 0 {
		return ids
	}
	var tree *tinybvh.BVH
	seed := f.scatterSeed()
	for _, p := range s.Placements {
		if p.Species != index || invalid[p.Candidate] {
			continue
		}
		tr, _ := f.Transform(p.Candidate)
		if tr.Offset == nil || tr.Offset.IsZero() {
			continue
		}
		if tree == nil {
			var err error
			tree, err = tinybvh.New(s.Mesh.Positions, s.Mesh.Indices, tinybvh.Options{Builder: tinybvh.Quick})
			if err != nil {
				break
			}
		}
		pin, err := nearestPin(&s.Mesh, tree, p.Position, p.Candidate)
		anchor, ok := pin.Anchor(&s.Mesh)
		if err != nil || !ok || anchor.Distance(p.Position) > matrix.Abs(f.offset(seed, p.Candidate))+.05 {
			ids = append(ids, p.Candidate)
		}
	}
	return ids
}

func (s *Session) snapFoliage(f *Foliage, index int, selected map[uint64]bool, snap func(matrix.Vec3, uint64) (FoliagePin, error)) error {
	targets := map[uint64]matrix.Vec3{}
	for _, p := range s.Placements {
		if p.Species == index && selected[p.Candidate] {
			targets[p.Candidate] = p.Position
		}
	}
	for _, pin := range f.Pins {
		if !selected[pin.Candidate] {
			continue
		}
		if pin.Hidden {
			return errors.New("reset an exclusion before snapping")
		}
		if _, ok := pin.Anchor(&s.Mesh); !ok {
			if !pin.HasAnchor {
				return errors.New("this detached pin needs a manual Move target")
			}
			targets[pin.Candidate] = pin.LastAnchor
		}
	}
	if len(targets) != len(selected) {
		return errors.New("select visible placements or detached pins")
	}
	// Apply replacements in source order to preserve spacing precedence.
	for i, pin := range f.Pins {
		if target, ok := targets[pin.Candidate]; ok {
			replacement, err := snap(target, pin.Candidate)
			if err != nil {
				return err
			}
			f.Pins[i] = replacement
			delete(targets, pin.Candidate)
		}
	}
	for _, p := range s.Placements {
		if p.Species != index {
			continue
		}
		if target, ok := targets[p.Candidate]; ok {
			pin, err := snap(target, p.Candidate)
			if err != nil {
				return err
			}
			f.Pins = append(f.Pins, pin)
		}
	}
	f.Overrides = slices.Clone(f.Overrides)
	for i, tr := range f.Overrides {
		if selected[tr.Candidate] {
			f.Overrides[i].Offset = nil
		}
	}
	f.Overrides = slices.DeleteFunc(f.Overrides, func(tr FoliageTransform) bool { return tr.empty() })
	return nil
}
