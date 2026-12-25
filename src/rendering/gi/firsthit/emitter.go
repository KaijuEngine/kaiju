// Copyright (c) 2015-present Brent Farris. MIT License.

package firsthit

import (
	"errors"
	"math"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

const (
	MaxEmissionSamples = 32
	emissionTickets    = 1 << 23
)

// EnableEmission separates visible radiance from diffuse reflection. Call
// once after Prepare, before the first Update. The uploaded material remains
// authoritative, including UV interpolation and the actual emissive texture.
// Each active triangle has nonzero probability even for a tiny textured spot.
// The table costs 8 + 12*emitters bytes. No state depends on a camera or light.
func (b *Batch) EnableEmission(faces []incident.Triangle, materials []MaterialFace, samples int) error {
	if b == nil || b.count < 1 || len(b.words) < headerWords || b.words[8] != 0 || b.words[11] != 0 ||
		samples < 1 || samples > MaxEmissionSamples || len(faces) == 0 || len(faces) > 65536 ||
		len(faces) != len(materials) || len(faces)*12 != int(b.words[3])-int(b.words[2]) {
		return errors.New("firsthit: invalid emitter setup")
	}
	// Reject stale inputs rather than silently omitting a packed emitter.
	packed, err := PackMaterials(materials)
	if err != nil || !slices.Equal(packed, b.words[b.words[3]:b.words[5]]) {
		return errors.New("firsthit: material data differs from prepared batch")
	}
	for i, f := range faces {
		at := int(b.words[2]) + 12*i
		for j, p := range f.P {
			for k, x := range p {
				if b.words[at+4*j+k] != math.Float32bits(float32(x)) {
					return errors.New("firsthit: emitter geometry differs from prepared batch")
				}
			}
		}
	}
	layout, err := planEmission(faces, materials)
	if err != nil {
		return err
	}
	size := layout.words()
	if size == 0 {
		return errors.New("firsthit: no active emitting triangles")
	}
	data := make([]uint32, len(b.words)+size)
	copy(data, b.words[:b.output])
	copy(data[b.output+size:], b.words[b.output:])
	if err := layout.fill(data[b.output:][:size], faces, materials, samples); err != nil {
		return err
	}
	data[11] = uint32(b.output)
	b.output += size
	data[7] = uint32(b.output)
	b.words = data
	return nil
}

type emissionLayout struct {
	count int
	total float64
}

func (e emissionLayout) words() int {
	if e.count == 0 {
		return 0
	}
	return 2 + 3*e.count
}

func planEmission(faces []incident.Triangle, materials []MaterialFace) (emissionLayout, error) {
	var e emissionLayout
	for i, f := range faces {
		if strength := float32(materials[i].Material.Strength); strength > 0 {
			area := emissionArea(f)
			if !(area > 0) {
				return emissionLayout{}, errors.New("firsthit: degenerate emitter area")
			}
			e.count++
			e.total += area * float64(strength)
		}
	}
	return e, nil
}

// A nil table checks ticket and weight representability without an upload.
func (e emissionLayout) fill(table []uint32, faces []incident.Triangle, materials []MaterialFace, samples int) error {
	// Reserve one integer ticket per triangle, then distribute the rest
	// proportional to area times strength. Store A / actual probability,
	// including that reservation and rounding, for the area estimator.
	n, total := e.count, e.total
	if table != nil {
		table[0], table[1] = uint32(samples), uint32(n)
	}
	var accumulated float64
	previous, row := 0, 0
	for i, f := range faces {
		strength := float32(materials[i].Material.Strength)
		if strength == 0 {
			continue
		}
		area := emissionArea(f)
		accumulated += area * float64(strength)
		end := row + 1 + int(math.Round((accumulated/total)*float64(emissionTickets-n)))
		weight := area * emissionTickets / float64(end-previous)
		if end <= previous || end > emissionTickets || !(float32(weight) > 0 && weight <= math.MaxFloat32) {
			return errors.New("firsthit: unrepresentable emitter probability")
		}
		if table != nil {
			at := 2 + 3*row
			table[at], table[at+1], table[at+2] = uint32(end), uint32(i), math.Float32bits(float32(weight))
		}
		previous, row = end, row+1
	}
	if previous != emissionTickets {
		return errors.New("firsthit: incomplete emitter distribution")
	}
	return nil
}

func emissionArea(f incident.Triangle) float64 {
	var p [3]matrix.Vec3T[float64]
	for j, v := range f.P {
		for k, x := range v {
			p[j][k] = float64(float32(x))
		}
	}
	return p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0])).Length() * .5
}
