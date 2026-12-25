// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
	"sync/atomic"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

const weightedDirections = 1024

// NewWeightedTransfer traces a fixed 1024 cosine directions per receiver at
// geometry preparation. Keep at most samples guarded representatives for
// runtime relighting. A weight is an exact integer count in 1024ths. Misses,
// backfaces and unsupported paths never donate their mass to other links.
// Unsupported reports failed replacements out of 1024 per receiver.
func NewWeightedTransfer(faces []incident.Triangle, materials []MaterialFace, receivers []Query, samples int) (*Transfer, error) {
	return newTransfer(faces, materials, receivers, samples, transferCentroid)
}

// NewStratifiedTransfer draws a guarded endpoint uniformly within each
// stratum. The draw is fixed in world space and independent of lamp edits.
func NewStratifiedTransfer(faces []incident.Triangle, materials []MaterialFace, receivers []Query, samples int) (*Transfer, error) {
	return newTransfer(faces, materials, receivers, samples, transferStratified)
}

// Point IDs already sort by original face (one material), then by the
// geometry-local kd ordering. Each interval counts all occurrences, even
// when the same donor represents multiple independently traced directions.
type transferStratum struct {
	first, last uint16
	priority    matrix.Float
}

type transferScratch struct {
	ids    [weightedDirections]uint16
	groups [weightedDirections]transferStratum
}

func (b *transferBuilder) compress(receivers []Query, limit int, reduction transferReduction) {
	t := b.t
	t.weights = make([]uint16, len(t.links))
	var lost atomic.Int32
	transferWorkers(len(receivers), func(start, end int) {
		var scratch transferScratch
		var unsupported int32
		for i := start; i < end; i++ {
			r := b.receiver(receivers[i])
			ids := scratch.ids[:0]
			for j := range weightedDirections {
				h, ok := b.trace(r, j)
				if !ok {
					continue
				}
				id := b.replace(r, h)
				if id == 0 {
					unsupported++
					continue
				}
				ids = append(ids, id)
			}
			if len(ids) == 0 {
				continue
			}
			slices.Sort(ids)
			row := i * limit
			var draw *rand.Rand
			if reduction == transferStratified {
				bits := func(k int) uint64 { return uint64(math.Float32bits(float32(r.p[k]))) }
				draw = rand.New(rand.NewPCG(bits(0)<<32|bits(1), bits(2)))
			}
			b.stratify(ids, scratch.groups[:0], t.links[row:row+limit], t.weights[row:row+limit], draw)
			if reduction == transferHierarchy {
				for k, id := range t.links[row : row+limit] {
					if id == 0 {
						break
					}
					t.links[row+k] = b.visibleGroup(r, id)
				}
			}
		}
		lost.Add(unsupported)
	})
	t.unsupported = int(lost.Load())
}

// Partition by original triangle first. This keeps a small visible patch
// from being swallowed by one large, differently colored wall. Never
// change the partition when intensity or material tint changes.
func (b *transferBuilder) stratify(ids []uint16, groups []transferStratum, links, weights []uint16, draw *rand.Rand) {
	for i := 0; i < len(ids); {
		start := i
		face := b.points[ids[i]-1].query.Face
		for i < len(ids) && b.points[ids[i]-1].query.Face == face {
			i++
		}
		groups = append(groups, b.interval(ids, uint16(start), uint16(i)))
	}
	if len(groups) > len(links) {
		// More distinct visible faces than links. Keep the largest
		// groups separate, subdivide the remaining ordered population
		// into equal probability strata. No candidate is discarded.
		slices.SortFunc(groups, func(a, c transferStratum) int {
			return cmp.Or(cmp.Compare(c.last-c.first, a.last-a.first), cmp.Compare(a.first, c.first))
		})
		n := len(links) / 2
		slices.SortFunc(groups[n:], func(a, c transferStratum) int { return cmp.Compare(a.first, c.first) })
		var ordered [quadDirections]uint16
		count, tail := 0, 0
		for i, g := range groups {
			if i == n {
				tail = count
			}
			size := copy(ordered[count:], ids[g.first:g.last])
			if i < n {
				groups[i].first, groups[i].last = uint16(count), uint16(count+size)
			}
			count += size
		}
		copy(ids, ordered[:count])
		groups = groups[:n]
		for i := range len(links) - n {
			a := tail + (count-tail)*i/(len(links)-n)
			z := tail + (count-tail)*(i+1)/(len(links)-n)
			groups = append(groups, transferStratum{first: uint16(a), last: uint16(z)})
		}
	}
	for len(groups) < len(links) {
		best := 0
		for i, g := range groups {
			if g.priority > groups[best].priority {
				best = i
			}
		}
		g := groups[best]
		if g.priority <= 0 {
			break
		}
		mid := (g.first + g.last) / 2
		groups[best] = b.interval(ids, g.first, mid)
		groups = append(groups, b.interval(ids, mid, g.last))
	}
	for i, g := range groups {
		if draw == nil {
			links[i] = b.representative(ids[g.first:g.last])
		} else {
			links[i] = ids[int(g.first)+draw.IntN(int(g.last-g.first))]
		}
		weights[i] = g.last - g.first
	}
}

// Prefer subdividing large surface footprints carrying appreciable mass.
// A repeated point has no spatial variance and never needs another link.
func (b *transferBuilder) interval(ids []uint16, first, last uint16) transferStratum {
	g := transferStratum{first: first, last: last}
	if ids[first] == ids[last-1] {
		return g
	}
	lo := b.points[ids[first]-1].position
	hi := lo
	for _, id := range ids[first+1 : last] {
		p := b.points[id-1].position
		lo, hi = matrix.Vec3Min(lo, p), matrix.Vec3Max(hi, p)
	}
	g.priority = matrix.Float(last-first) * lo.Subtract(hi).LengthSquared()
	return g
}

// Select the actual guarded endpoint closest to the stratum centroid.
// Sampling the centroid itself could put light through a partition.
func (b *transferBuilder) representative(ids []uint16) uint16 {
	var center matrix.Vec3
	for _, id := range ids {
		center.AddAssign(b.points[id-1].position)
	}
	center.ScaleAssign(1 / matrix.Float(len(ids)))
	chosen := ids[0]
	best := matrix.FloatMax
	for _, id := range ids {
		d := b.points[id-1].position.Subtract(center).LengthSquared()
		if d < best {
			best, chosen = d, id
		}
	}
	return chosen
}

func (t *Transfer) gatherWeighted(start, end int) bool {
	for i := start; i < end; i++ {
		from := i * t.samples
		weights := t.weights[from:][:t.samples]
		var r, g, b matrix.Float
		for j, id := range t.links[from:][:t.samples] {
			if id == 0 {
				break
			}
			w := matrix.Float(weights[j])
			v := &t.radiance[id]
			r += v[0] * w
			g += v[1] * w
			b += v[2] * w
		}
		value := matrix.Vec3{r / weightedDirections, g / weightedDirections, b / weightedDirections}
		if !materialRange(value, 65504) {
			return false
		}
		t.values[i] = value
	}
	return true
}
