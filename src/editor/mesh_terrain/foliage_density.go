package mesh_terrain

import (
	"errors"
	"math"
	"math/rand/v2"

	"kaijuengine.com/matrix"
)

// Erase uses the expected count for the circular footprint. Repeated
// strokes stop thinning at that target. Explicit selections bypass it.
func (f *Foliage) eraseCandidates(ids []uint64, radius matrix.Float) []uint64 {
	if f.EraseDensity == 0 || f.Density == 0 {
		return ids
	}
	target := matrix.Round(math.Pi * radius * radius * f.Density * f.EraseDensity)
	if target >= matrix.Float(len(ids)) {
		return nil
	}
	return f.thin(ids, int(target))
}

func (f *Foliage) thin(ids []uint64, keep int) []uint64 {
	// Avoid preferentially removing one side of a region in face order.
	rng := rand.New(rand.NewPCG(f.scatterSeed(), uint64(len(ids))))
	rng.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	return ids[keep:]
}

// Reapply uses the pre-stroke count so overlapping dabs do not multiply
// the adjustment. Added points come from the same species scatter rules.
func (s *Session) reapplyDensity(f *Foliage, index int, edit FoliageEdit, snap func(matrix.Vec3, uint64) (FoliagePin, error)) error {
	if f.DensityAdjustmentFactor == 1 {
		return nil
	}
	within := func(p matrix.Vec3) bool {
		return edit.Radius == 0 || p.SquareDistance(edit.Center) <= edit.Radius*edit.Radius
	}
	start := s.Placements
	if s.Stroking() {
		start = s.history.strokePlacements
	}
	n := 0
	for _, p := range start {
		if p.Species == index && within(p.Position) {
			n++
		}
	}
	target := int(matrix.Round(matrix.Float(n) * f.DensityAdjustmentFactor))
	if target > 100000 {
		return errors.New("density adjustment would exceed 100000 plants")
	}
	current, err := Scatter(&s.Mesh, []Foliage{*f})
	if err != nil {
		return err
	}
	ids := []uint64{}
	existing := map[uint64]bool{}
	for _, pin := range f.Pins {
		existing[pin.Candidate] = true
	}
	g := make(foliageGrid)
	generated := 0
	for _, p := range current {
		if within(p.Position) {
			ids = append(ids, p.Candidate)
			if !existing[p.Candidate] {
				generated++
			}
		}
		existing[p.Candidate] = true
		if f.Spacing > 0 {
			g.reserve(p.Position, f.Spacing)
		}
	}
	if f.DensityAdjustmentFactor < 1 && target < len(ids) {
		temp := *s
		temp.Placements = current
		erase := FoliageEdit{Action: "erase", Candidates: f.thin(ids, target)}
		if err := temp.editPins(f, 0, erase, snap); err != nil {
			return err
		}
		f.cleanupTransforms(current, 0, erase)
		return nil
	}
	if f.DensityAdjustmentFactor <= 1 || len(ids) >= target {
		return nil
	}
	denser := *f
	// Previous passes may already have pinned candidates above the
	// original density. Expand the sequence to reach new candidates.
	if generated > 0 {
		denser.Density *= max(f.DensityAdjustmentFactor, matrix.Float(target)/matrix.Float(generated))
	} else {
		denser.Density *= f.DensityAdjustmentFactor
	}
	candidates, err := Scatter(&s.Mesh, []Foliage{denser})
	if err != nil {
		return err
	}
	remaining := target - len(ids)
	rng := rand.New(rand.NewPCG(f.scatterSeed(), uint64(target)))
	rng.Shuffle(len(candidates), func(i, j int) { candidates[i], candidates[j] = candidates[j], candidates[i] })
	for _, p := range candidates {
		if existing[p.Candidate] || !within(p.Position) || f.Spacing > 0 && !g.insert(p.Position, f.Spacing) {
			continue
		}
		pin, err := snap(p.Position, p.Candidate)
		if err != nil {
			return err
		}
		f.Pins = append(f.Pins, pin)
		remaining--
		if remaining == 0 {
			break
		}
	}
	return nil
}
