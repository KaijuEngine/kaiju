// Copyright (c) 2015-present Brent Farris. MIT License.

package lighting

import (
	"errors"
	"fmt"
	"math"

	"kaijuengine.com/matrix"
)

// The first four words contain the number of regions and three reserved
// words. A region header contains origin.xyz, 1/spacing, size.xyz, data
// offset in words. Each probe holds four half-precision RGB coefficients
// followed by six UNORM8 axial distances, a reserved byte and a validity byte.
// This exact layout is shared with the surface shader.
const (
	MaxProbeRegions  = 128
	MaxProbeBytes    = 512 << 20
	probeHeaderWords = 4
	probeGridWords   = 8
	probeWords       = 8
)

// ProbeGrid starts at its first lattice point. Adjacent samples vary along X
// first. Origin and spacing are represented at shader precision.
type ProbeGrid struct {
	Origin  matrix.Vec3
	Spacing matrix.Float
	Size    [3]int
}

// Count validates the grid before multiplying dimensions or allocating.
func (g ProbeGrid) Count() (int, error) {
	inv := float32(1 / g.Spacing)
	if !(inv > 0 && inv <= math.MaxFloat32) || float32(g.Spacing) > math.MaxFloat32 {
		return 0, errors.New("invalid GI probe spacing")
	}
	count := 1
	for i, n := range g.Size {
		if n < 3 || n > MaxProbeBytes/(4*probeWords*count) {
			return 0, errors.New("invalid GI probe dimensions")
		}
		o := float32(g.Origin[i])
		end := o + float32(n-1)/inv
		if !(o >= -math.MaxFloat32 && end <= math.MaxFloat32 && end > o && o+1/inv > o && end-1/inv < end) {
			return 0, errors.New("GI probe grid exceeds shader precision")
		}
		count *= n
	}
	return count, nil
}

// ProbeBytes is the size of a single decoded field or GPU buffer.
func ProbeBytes(regions, samples int) int {
	return 4 * (probeHeaderWords + probeGridWords*regions + probeWords*samples)
}

// ProbeResidentBytes counts the retained CPU field and one GPU buffer
// shared by all views on the device. Allocation padding is driver specific.
func ProbeResidentBytes(regions, samples int) int {
	return 2 * ProbeBytes(regions, samples)
}

// ProbeField is immutable after publication. All views can share Words.
type ProbeField struct {
	Words []uint32
}

func NewProbeField(grids []ProbeGrid) (*ProbeField, error) {
	if len(grids) == 0 || len(grids) > MaxProbeRegions {
		return nil, errors.New("invalid GI region count")
	}
	var offset [MaxProbeRegions]int
	total := 0
	for i, g := range grids {
		count, err := g.Count()
		if err != nil {
			return nil, fmt.Errorf("GI region %d: %w", i, err)
		}
		offset[i] = ProbeBytes(len(grids), total) / 4
		total += count
		if ProbeBytes(len(grids), total) > MaxProbeBytes {
			return nil, errors.New("GI probe field is too large")
		}
	}
	w := make([]uint32, ProbeBytes(len(grids), total)/4)
	w[0] = uint32(len(grids))
	for i, g := range grids {
		h := w[probeHeaderWords+i*probeGridWords:]
		for axis := range 3 {
			h[axis] = math.Float32bits(float32(g.Origin[axis]))
			h[4+axis] = uint32(g.Size[axis])
		}
		h[3] = math.Float32bits(float32(1 / g.Spacing))
		h[7] = uint32(offset[i])
	}
	return &ProbeField{Words: w}, nil
}

// SetProbe packs irradiance divided by pi (constant, X, Y, Z) and blocker
// distances in cell units (+X, -X, +Y, -Y, +Z, -Z). Invalid probes stay zero.
func (f *ProbeField) SetProbe(index int, sh [4]matrix.Vec3, visibility [6]matrix.Float) error {
	w := f.Words[probeHeaderWords+int(f.Words[0])*probeGridWords:]
	if index < 0 || index >= len(w)/probeWords {
		return errors.New("invalid GI probe index")
	}
	var packed [probeWords]uint32
	for i, c := range sh {
		for channel, value := range c {
			if !(value >= -65504 && value <= 65504) {
				return errors.New("GI coefficient outside finite half range")
			}
			k := i*3 + channel
			packed[k/2] |= uint32(matrix.PackHalf(float32(value))) << (16 * (k % 2))
		}
	}
	for i, d := range visibility {
		if !(d >= 0) {
			return errors.New("invalid GI visibility distance")
		}
		packed[6+i/4] |= uint32(min(d, 1)*255+0.5) << (8 * (i % 4))
	}
	packed[7] |= 0xff000000
	copy(w[index*probeWords:], packed[:])
	return nil
}

func probeFloat(w uint32) matrix.Float { return matrix.Float(math.Float32frombits(w)) }

// Sample is the CPU reference for the surface shader. The result includes
// edge fading. Sky and ambient lighting remain independent of this field.
// The normal must be a unit direction in world space.
func (f *ProbeField) Sample(pos, normal matrix.Vec3) (sum matrix.Vec3, coverage matrix.Float) {
	if f == nil || len(f.Words) == 0 || pos.IsNaN() || pos.IsInf(0) || normal.IsNaN() || normal.IsInf(0) {
		return
	}
	w := f.Words
	for r := 0; r < int(w[0]) && coverage < 1; r++ {
		h := w[probeHeaderWords+r*probeGridWords:]
		p := pos.Subtract(matrix.Vec3{probeFloat(h[0]), probeFloat(h[1]), probeFloat(h[2])}).Scale(probeFloat(h[3]))
		edge := matrix.Float(1)
		for a := range 3 {
			edge = min(edge, p[a], matrix.Float(h[4+a]-1)-p[a])
		}
		if edge <= 0 {
			continue
		}
		rgb, ok := sampleProbeGrid(w[h[7]:], int(h[4]), int(h[5]), p, normal)
		if !ok {
			continue
		}
		weight := (1 - coverage) * (edge * edge * (3 - 2*edge))
		sum = sum.Add(rgb.Scale(weight))
		coverage += weight
	}
	return
}

func sampleProbeGrid(words []uint32, nx, ny int, p, n matrix.Vec3) (matrix.Vec3, bool) {
	var sum matrix.Vec3
	var total matrix.Float
	for corner := range 8 {
		x := int(p[0]) + (corner & 1)
		y := int(p[1]) + ((corner >> 1) & 1)
		z := int(p[2]) + (corner >> 2)
		d := p.Subtract(matrix.NewVec3(x, y, z))
		weight := (1 - matrix.Abs(d[0])) * (1 - matrix.Abs(d[1])) * (1 - matrix.Abs(d[2]))
		// Smooth the back-facing rejection across a quarter cell so a
		// moving receiver does not pop when a probe crosses its normal plane.
		behind := d.Dot(n)
		u := matrix.Clamp(behind*4, 0, 1)
		weight *= 1 - u*u*(3-2*u)
		if weight <= 0 {
			continue
		}
		w := words[(x+nx*(y+ny*z))*probeWords:]
		if w[7]>>24 == 0 {
			continue
		}
		for a, s := range d {
			idx := a * 2
			if s < 0 {
				idx++
			}
			dist := matrix.Float(byte(w[6+idx/4]>>(8*(idx%4)))) / 255
			limit := dist + .01
			if behind > 0 && dist < 1 {
				limit = dist - .002
			}
			if matrix.Abs(s) > limit {
				weight = 0
				break
			}
		}
		if weight == 0 {
			continue
		}
		var c [4]matrix.Vec3
		for k := range 12 {
			c[k/3][k%3] = matrix.Float(matrix.UnpackHalf(uint16(w[k/2] >> (16 * (k % 2)))))
		}
		rgb := c[0].Add(c[1].Scale(n[0])).Add(c[2].Scale(n[1])).Add(c[3].Scale(n[2]))
		sum = sum.Add(rgb.Scale(weight))
		total += weight
	}
	if total < 1e-5 {
		return matrix.Vec3{}, false
	}
	return matrix.Vec3Max(matrix.Vec3Zero(), sum.Scale(1/total)), true
}
