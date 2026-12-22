//go:build debug && editor && !F64

// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"encoding/binary"
	"math"
	"math/bits"
	"runtime"
	"sync"

	"kaijuengine.com/integration_testing/gilab/meshgi"
	"kaijuengine.com/matrix"
)

// Four consecutive RGBA8_UNORM texels per entry. The first two hold the
// signed cell and oriented instance, then fractional xyz + octahedral nx,
// then sqrt(indirect RGB / 4) + octahedral ny. Experiments 23–26 change
// the last two texels to encode incident light. See meshEnergy.
const meshTableWidth = 512

type meshTable struct {
	pixels  []byte
	samples []meshgi.Sample
	spacing matrix.Float
	energy  bool
}

func newMeshTable(cfg meshgi.Config) meshTable {
	capacity := cfg.Pages * 16
	slots := max(128, 1<<bits.Len(uint(2*capacity-1)))
	return meshTable{make([]byte, slots*16), make([]meshgi.Sample, 0, capacity), cfg.Spacing, cfg.Energy || cfg.Differential || cfg.Selective || cfg.Indexed}
}

func meshByte(x matrix.Float) byte { return byte(255*min(1, max(0, x)) + .5) }

func meshOct(n matrix.Vec3) (byte, byte) {
	scale := 1 / (matrix.Abs(n[0]) + matrix.Abs(n[1]) + matrix.Abs(n[2]))
	x, y := n[0]*scale, n[1]*scale
	if n[2] < 0 {
		x, y = 1-matrix.Abs(y), 1-matrix.Abs(x)
		if n[0] < 0 {
			x = -x
		}
		if n[1] < 0 {
			y = -y
		}
	}
	return meshByte(x*.5 + .5), meshByte(y*.5 + .5)
}

// The key already supplies the major axis and sign. Quantize the two
// tangent slopes in six bits each, keeping axial normals exact. Use the
// remaining four bits as a shared RGB exponent. A single fixed scale
// otherwise loses subtle indirect light or clips bright incident light.
func meshEnergy(raw []byte, axis int, n, incident matrix.Vec3) (clipped int) {
	peak := max(incident[0], incident[1], incident[2])
	// Next power of two, clamped to [2^-10, 2^5].
	exp := min(132, max(117, int(math.Float32bits(peak)>>23)+1))
	inv := math.Float32frombits(uint32(254-exp) << 23)
	e := byte(exp - 117)
	d := 31 / matrix.Abs(n[axis])
	raw[11] = byte(n[(axis+1)%3]*d+31.5) | (e&3)<<6
	raw[15] = byte(n[(axis+2)%3]*d+31.5) | (e>>2)<<6
	for i, v := range incident {
		if v > 32 {
			clipped++
		}
		raw[12+i] = meshByte(v * inv)
	}
	return clipped
}

func (t *meshTable) pack(samples []meshgi.Sample) (dropped, clipped int) {
	return t.packLayers(samples, len(samples), 0)
}

func (t *meshTable) packLayers(samples []meshgi.Sample, fine int, coarseSpacing matrix.Float) (dropped, clipped int) {
	clear(t.pixels)
	mask := uint32(len(t.pixels)/16 - 1)
	for i := range samples {
		s := &samples[i]
		a := 0
		for k := 1; k < 3; k++ {
			if matrix.Abs(s.Normal[k]) > matrix.Abs(s.Normal[a]) {
				a = k
			}
		}
		tag := s.Instance*8 + a*2 + 1
		if s.Normal[a] < 0 {
			tag++
		}
		spacing := t.spacing
		if coarseSpacing > 0 {
			// Both layers share one hash table. Keep layer identity in
			// the key so a fine and coarse cell can never alias.
			if tag <= 0 || tag >= 32768 {
				dropped++
				continue
			}
			if i >= fine {
				spacing = coarseSpacing
				tag |= 32768
			}
		}
		p := s.Position.Scale(1 / spacing)
		p[a] += .5
		x, y, z := matrix.Floor(p[0]), matrix.Floor(p[1]), matrix.Floor(p[2])
		if tag <= 0 || tag > 65535 || min(x, y, z) < -32768 || max(x, y, z) >= 32768 {
			dropped++
			continue
		}
		cx, cy, cz := uint32(uint16(int32(x))), uint32(uint16(int32(y))), uint32(uint16(int32(z)))
		hash := cx*73856093 ^ cy*19349663 ^ cz*83492791 ^ uint32(tag)*2654435761
		if t.energy {
			// Mix upper bits into the index before masking. In particular,
			// bit 15 carries the layer tag and would otherwise be lost.
			hash ^= hash >> 16
		}
		inserted := false
		for probe := range uint32(32) {
			at := ((hash + probe) & mask) * 16
			raw := t.pixels[at : at+16]
			if binary.LittleEndian.Uint16(raw[6:]) != 0 {
				continue
			}
			binary.LittleEndian.PutUint16(raw, uint16(cx))
			binary.LittleEndian.PutUint16(raw[2:], uint16(cy))
			binary.LittleEndian.PutUint16(raw[4:], uint16(cz))
			binary.LittleEndian.PutUint16(raw[6:], uint16(tag))
			raw[8], raw[9], raw[10] = meshByte(p[0]-x), meshByte(p[1]-y), meshByte(p[2]-z)
			if t.energy {
				clipped += meshEnergy(raw, a, s.Normal, s.Indirect)
				inserted = true
				break
			}
			raw[11], raw[15] = meshOct(s.Normal)
			for j, c := range s.Indirect {
				if c > 4 {
					clipped++
				}
				raw[12+j] = meshByte(matrix.Sqrt(max(0, c) * .25))
			}
			inserted = true
			break
		}
		if !inserted {
			dropped++
		}
	}
	return dropped, clipped
}

// Both modes share the same six static point-light shadow faces. The
// directions are not normalized, so hit.T is the major-axis depth.
const meshShadowSide = 384

func meshShadow(scene *meshgi.Scene, light meshgi.Light) []byte {
	const side = meshShadowSide
	pixels := make([]byte, side*side*6*4)
	workers := runtime.GOMAXPROCS(0)
	var wg sync.WaitGroup
	for worker := range workers {
		wg.Go(func() {
			for row := worker; row < 6*side; row += workers {
				face, y := row/side, row%side
				axis := face / 2
				var d matrix.Vec3
				d[axis] = matrix.Float(1 - 2*(face%2))
				d[(axis+2)%3] = 2*(matrix.Float(y)+.5)/side - 1
				for x := range side {
					d[(axis+1)%3] = 2*(matrix.Float(x)+.5)/side - 1
					v := uint16(65535)
					if hit, ok := scene.Trace(light.Position, d, 64); ok {
						v = uint16(min(65535, hit.T*1024+.5))
					}
					offset := 4 * ((6*y+face)*side + x)
					binary.LittleEndian.PutUint16(pixels[offset:], v)
					pixels[offset+3] = 255
				}
			}
		})
	}
	wg.Wait()
	return pixels
}
