// Copyright (c) 2015-present Brent Farris. MIT License.
package mesh_terrain

import (
	"errors"
	"math/rand/v2"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/terrainvt"
)

func (f *Foliage) RVTTargets() [4]string {
	return [4]string{f.RuntimeVirtualTexture, f.AdditionalVirtualTextures[0], f.AdditionalVirtualTextures[1], f.AdditionalVirtualTextures[2]}
}

func (f *Foliage) validateSettings() error {
	if err := validateRVTTargets(f.RVTTargets()); err != nil {
		return err
	}
	if f.MainPass != "" && !slices.Contains(ToolChoices("foliage", "plantMainPass"), f.MainPass) {
		return errors.New("unknown RVT main pass mode")
	}
	w := terrainvt.WriterSettings{SortPriority: f.SortPriority, SkipMips: f.SkipMips, MinCoverage: f.MinCoverage}
	if err := w.Validate(); err != nil {
		return err
	}
	if !validNumber(f.EraseDensity) || f.EraseDensity < 0 || f.EraseDensity > 1 || !validNumber(f.DensityAdjustmentFactor) || f.DensityAdjustmentFactor < 0 || f.DensityAdjustmentFactor > 1000 {
		return errors.New("erase density must be in 0..1 and reapply density factor in 0..1000")
	}
	if f.SingleMode != "" && !slices.Contains(ToolChoices("foliage", "plantSingleMode"), f.SingleMode) {
		return errors.New("unknown single placement mode")
	}
	if f.Scaling != "" && !slices.Contains(ToolChoices("foliage", "plantScaling"), f.Scaling) {
		return errors.New("unknown scale mode")
	}
	for _, axis := range [][2]matrix.Float{{f.MinScaleY, f.MaxScaleY}, {f.MinScaleZ, f.MaxScaleZ}} {
		if !validNumber(axis[0]) || !validNumber(axis[1]) || axis[0] <= 0 || axis[0] > axis[1] {
			return errors.New("axis scales need ordered positive ranges")
		}
	}
	for _, angle := range []matrix.Float{f.RandomPitch, f.AlignMaxAngle} {
		if !validNumber(angle) || angle < 0 || angle > 180 {
			return errors.New("pitch and alignment limits must be in 0..180 degrees")
		}
	}
	if !validNumber(f.SingleRadius) || f.SingleRadius < 0 || !validNumber(f.OffsetRange) || f.OffsetRange < 0 || !validNumber(f.Offset+f.OffsetRange) {
		return errors.New("single radius and offset range must be finite and nonnegative")
	}
	for _, filter := range f.channels() {
		if filter.mode != "" && !slices.Contains(ToolChoices("foliage", "plantRedMask"), filter.mode) {
			return errors.New("unknown vertex color mask mode")
		}
		if !validNumber(filter.threshold) || filter.threshold < 0 || filter.threshold > 1 {
			return errors.New("vertex color thresholds must be in 0..1")
		}
	}
	for _, weight := range []matrix.Float{f.MinWeight, f.ExcludeWeight} {
		if !validNumber(weight) || weight < 0 || weight > 1 {
			return errors.New("foliage channel thresholds must be in 0..1")
		}
	}
	return nil
}

type foliageFilter struct {
	channel   int
	mode      string
	threshold matrix.Float
}

type foliageFilters []foliageFilter

func (f *Foliage) channels() [4]foliageFilter {
	return [4]foliageFilter{{0, f.RedMask, f.RedThreshold}, {1, f.GreenMask, f.GreenThreshold}, {2, f.BlueMask, f.BlueThreshold}, {3, f.AlphaMask, f.AlphaThreshold}}
}

func (f *Foliage) colorFilters() foliageFilters {
	var active foliageFilters
	for _, filter := range f.channels() {
		if filter.mode == "above" || filter.mode == "below" {
			active = append(active, filter)
		}
	}
	return active
}

func (filters foliageFilters) accepts(m *Mesh, corners [3]uint32, weights matrix.Vec3) bool {
	for _, filter := range filters {
		// Unpainted vertices have the same white default as the renderer.
		value := matrix.Float(1)
		if len(m.Colors) > 0 {
			a, b, c := m.Colors[corners[0]], m.Colors[corners[1]], m.Colors[corners[2]]
			start := matrix.Float(a[filter.channel])
			value = start + (matrix.Float(b[filter.channel])-start)*weights[1] + (matrix.Float(c[filter.channel])-start)*weights[2]
		}
		if filter.mode == "above" && value < filter.threshold || filter.mode == "below" && value > filter.threshold {
			return false
		}
	}
	return true
}

func (f *Foliage) surfaceNormal(m *Mesh, face matrix.Vec3, corners [3]uint32, weights matrix.Vec3) matrix.Vec3 {
	if f.AverageNormal && len(m.Normals) > 0 {
		n := m.Normals[corners[0]].Scale(weights[0]).Add(m.Normals[corners[1]].Scale(weights[1])).Add(m.Normals[corners[2]].Scale(weights[2]))
		if n.LengthSquared() > matrix.FloatEpsilon {
			return n.Normal()
		}
	}
	return face
}

// A separate stream keeps the distribution, scale and yaw unchanged when
// an artist adjusts the offset range.
func (f *Foliage) offset(seed, candidate uint64) matrix.Float {
	if f.OffsetRange == 0 {
		return f.Offset
	}
	rng := rand.New(rand.NewPCG(seed^0xa57ef92d, candidate))
	return f.Offset + matrix.Float(rng.Float32())*f.OffsetRange
}

func (f *Foliage) instanceScale(x matrix.Float, rng *rand.Rand) matrix.Vec3 {
	result := matrix.NewVec3XYZ(f.MinScale + x*(f.MaxScale-f.MinScale))
	if f.Scaling == "" || f.Scaling == "uniform" {
		return result
	}
	// Locked axes share the fraction within each axis's own interval.
	y, z := matrix.Float(rng.Float32()), matrix.Float(rng.Float32())
	switch f.Scaling {
	case "lockXY":
		y = x
	case "lockXZ":
		z = x
	case "lockYZ":
		z = y
	}
	result[1] = f.MinScaleY + y*(f.MaxScaleY-f.MinScaleY)
	result[2] = f.MinScaleZ + z*(f.MaxScaleZ-f.MinScaleZ)
	return result
}
