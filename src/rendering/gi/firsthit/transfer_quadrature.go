// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"errors"
	"sync/atomic"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// NewQuadratureTransfer is the live accuracy control. It retains actual
// first hits, independent of the current camera and lamp. The material
// descriptors and pixels are borrowed and must remain immutable. A material
// change requires a fresh operator. The comparison uses a fixed 4096-ray
// preparation and at most 48 representatives regardless of the control's
// nominal direction setting.
func NewQuadratureTransfer(faces []incident.Triangle, materials []MaterialFace, receivers []Query, samples int) (*Transfer, error) {
	return newTransfer(faces, materials, receivers, samples, transferQuadrature)
}

type quadrature struct {
	materials           []MaterialFace
	faces               []transferFace
	receivers           []Query
	records             []quadRecord
	widths              []uint8
	limit, count, extra int
}

func (q *quadrature) bytes() int {
	if q == nil {
		return 0
	}
	return int(unsafe.Sizeof(*q)) + q.extra + cap(q.materials)*int(unsafe.Sizeof(MaterialFace{})) + cap(q.faces)*int(unsafe.Sizeof(transferFace{})) + cap(q.receivers)*int(unsafe.Sizeof(Query{})) + cap(q.records)*5 + cap(q.widths)
}

// A record identifies a triangle and a direction, plus positive mass in
// units of 1/4096. Misses and back faces never increase another hit's mass.
type quadRecord [5]byte

func packQuad(face, ray uint16, mass int) quadRecord {
	n := uint16(mass - 1)
	return quadRecord{byte(face), byte(face >> 8), byte(ray), byte(ray>>8) | byte(n<<4), byte(n >> 4)}
}
func (r quadRecord) unpack() (uint16, int, int) {
	return uint16(r[0]) | uint16(r[1])<<8, int(r[2]) | int(r[3]&15)<<8, 1 + int(r[3]>>4) + int(r[4])<<4
}

// Split along the largest sum of squared deviations in world position,
// normal and linear diffuse color. Keep the original hit nearest each mean.
const quadDirections = 4096

type quadHit struct {
	face, ray uint16
	key       [9]matrix.Float
}
type quadBin struct {
	hits  []quadHit
	axis  int
	mean  [9]matrix.Float
	score matrix.Float
}

func quadPartition(h []quadHit) quadBin {
	b := quadBin{hits: h}
	for i := range h {
		for k, v := range h[i].key {
			b.mean[k] += v
		}
	}
	for i := range b.mean {
		b.mean[i] /= matrix.Float(len(h))
	}
	var err [9]matrix.Float
	for i := range h {
		for k, v := range h[i].key {
			d := v - b.mean[k]
			err[k] += d * d
		}
	}
	for k, v := range err {
		if v > b.score {
			b.axis, b.score = k, v
		}
	}
	return b
}
func quadReduce(h []quadHit, limit int) []quadBin {
	if len(h) == 0 {
		return nil
	}
	return quadRefine([]quadBin{quadPartition(h)}, limit)
}

func quadRefine(bins []quadBin, limit int) []quadBin {
	for len(bins) < limit {
		j := -1
		for i, b := range bins {
			if b.score > 0 && (j < 0 || b.score > bins[j].score) {
				j = i
			}
		}
		if j < 0 {
			break
		}
		b := bins[j]
		n := 0
		for i := range b.hits {
			if b.hits[i].key[b.axis] < b.mean[b.axis] {
				b.hits[n], b.hits[i] = b.hits[i], b.hits[n]
				n++
			}
		}
		if n == 0 || n == len(b.hits) {
			bins[j].score = 0
			continue
		}
		bins[j] = quadPartition(b.hits[:n])
		bins = append(bins, quadPartition(b.hits[n:]))
	}
	return bins
}
func (b quadBin) sample() quadHit {
	best := matrix.FloatMax
	var s quadHit
	for i := range b.hits {
		var d matrix.Float
		for k, x := range b.hits[i].key {
			d += (x - b.mean[k]) * (x - b.mean[k])
		}
		if d < best {
			best = d
			s = b.hits[i]
		}
	}
	return s
}

func (b *transferBuilder) buildQuadrature(receivers []Query, materials []MaterialFace, stable bool) (*Transfer, error) {
	t := b.t
	t.samples = quadDirections
	n := len(receivers)
	q := &quadrature{materials: materials, faces: b.faces, receivers: receivers, limit: min(48, 1000000/n), widths: make([]uint8, n)}
	layout, err := planMaterials(materials)
	if err != nil {
		return nil, err
	}
	// The engine counts borrowed image pixels separately as ray mirrors.
	q.extra = len(layout.sets)*int(unsafe.Sizeof(Material{})) + len(layout.tiles)*int(unsafe.Sizeof(Tile{}))
	q.records = make([]quadRecord, n*q.limit)
	t.quad = q
	t.values = make([]matrix.Vec3, n)
	var patches []uint16
	if stable {
		patches = b.coplanarPatches()
	}
	var failed atomic.Bool
	transferWorkers(n, func(start, end int) {
		h := make([]quadHit, 0, quadDirections)
		for i := start; i < end; i++ {
			r := b.receiver(receivers[i])
			h = h[:0]
			for j := range quadDirections {
				hit, ok := b.trace(r, j)
				if !ok {
					continue
				}
				a := quadHit{face: uint16(hit.Face), ray: uint16(j)}
				p, normal := b.point(hit), b.faces[hit.Face].normal
				if !stable {
					color, _ := materials[hit.Face].Sample(hit.U, hit.V)
					for k := range 3 {
						a.key[k+6] = 4 * color[k]
					}
				}
				for k := range 3 {
					a.key[k] = p[k]
					a.key[k+3] = 2 * normal[k]
				}
				h = append(h, a)
			}
			var bins []quadBin
			if stable {
				bins = patchBins(h, patches, q.limit)
			} else {
				bins = quadReduce(h, q.limit)
			}
			q.widths[i] = uint8(len(bins))
			for j, bin := range bins {
				a := bin.sample()
				record := packQuad(a.face, a.ray, len(bin.hits))
				// A different winner or barycentric convention would change
				// visibility at thin geometry. Compare once, before publication.
				got, _, ok := b.recoverHit(r, record)
				want, found := b.trace(r, int(a.ray))
				if !ok || !found || got != want {
					failed.Store(true)
					return
				}
				q.records[i*q.limit+j] = record
			}
		}
	})
	if failed.Load() {
		return nil, errors.New("firsthit: inconsistent first-hit reconstruction")
	}
	for _, v := range q.widths {
		q.count += int(v)
	}
	return t, nil
}

func (b *transferBuilder) recoverHit(r transferReceiver, record quadRecord) (Query, int, bool) {
	face, j, mass := record.unpack()
	p := b.t.vertices[3*int(face):]
	_, u, v, ok := tinybvh.IntersectTriangle(tinybvh.Ray{Origin: r.p, Direction: r.direction(j, quadDirections), Limit: 4e6}, p[0], p[1], p[2])
	return Query{Face: uint32(face), U: u, V: v}, mass, ok
}

func (t *Transfer) gatherQuadrature(start, end int, lights []incident.Source) bool {
	q := t.quad
	b := transferBuilder{t: t, faces: q.faces}
	for i := start; i < end; i++ {
		r := b.receiver(q.receivers[i])
		var sum matrix.Vec3
		for _, record := range q.records[i*q.limit:][:q.widths[i]] {
			hit, mass, ok := b.recoverHit(r, record)
			if !ok {
				return false
			}
			f := q.faces[hit.Face]
			p := b.point(hit)
			color, value := q.materials[hit.Face].Sample(hit.U, hit.V)
			if color != (matrix.Vec3{}) {
				d := transferDonor{point: p, normal: f.normal, origin: p.Add(f.lift)}
				for _, l := range lights {
					if l.Radiance != (matrix.Vec3{}) {
						value.AddAssign(t.direct(&d, l).Multiply(color))
					}
				}
			}
			sum.AddAssign(value.Scale(matrix.Float(mass) / quadDirections))
		}
		if !materialRange(sum, 65504) {
			return false
		}
		t.values[i] = sum
	}
	return true
}
