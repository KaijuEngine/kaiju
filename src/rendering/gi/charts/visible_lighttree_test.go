// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

// A spatial proposal only. No visibility, transfer coefficients or
// receiver-dependent tables. The sums are luminance of outgoing radiance
// B and energy B/(Nl*pL), where pL is the lamp's donor-area density.
// FP32 layout: 64 bytes per node, 8 per sort key. At most 8,191 nodes
// and 4,096 keys, or 556,992 bytes excluding headers and the caller's pool.
type sourceNode struct {
	energy, brightness           float64
	center, normal, spread       matrix.Vec3
	offset, normalVar, offsetVar matrix.Float
}

type sourceTree struct {
	nodes []sourceNode
	keys  []uint64
}

// Fixed scene bounds, 10 bits per axis. Low 12 bits of the complete key
// retain the original lamp index and uniquely order Morton collisions.
func sourceMorton(p, lo, hi matrix.Vec3) uint64 {
	var key uint64
	for k, x := range p {
		if hi[k] <= lo[k] {
			continue
		}
		v := uint64(min(1023, max(0, 1024*(x-lo[k])/(hi[k]-lo[k]))))
		v = (v | v<<16) & 0x030000ff
		v = (v | v<<8) & 0x0300f00f
		v = (v | v<<4) & 0x030c30c3
		v = (v | v<<2) & 0x09249249
		key |= v << k
	}
	return key
}

func buildSourceTree(w *areaWorld, pool []areaSample, l incident.Source) *sourceTree {
	if len(pool) != sourceLampRays || sourceLampRays != 4096 || l.Kind != incident.PointSource {
		panic("source tree requires exactly 4096 point-lamp samples")
	}
	tree := &sourceTree{keys: make([]uint64, 0, len(pool))}
	for i, s := range pool {
		if s.light != (matrix.Vec3{}) {
			tree.keys = append(tree.keys, uint64(i))
		}
	}
	count := len(tree.keys)
	if count == 0 {
		return tree
	}
	lo, hi := w.faces[0].P[0], w.faces[0].P[0]
	for _, f := range w.faces {
		for _, p := range f.P {
			lo, hi = matrix.Vec3Min(lo, p), matrix.Vec3Max(hi, p)
		}
	}
	for i, index := range tree.keys {
		tree.keys[i] |= sourceMorton(pool[index].p, lo, hi) << 12
	}
	slices.Sort(tree.keys)
	tree.nodes = make([]sourceNode, 2*count-1)
	// Balanced preorder. Splitting a range of m keys places its children
	// at i+1 and i+2*floor(m/2), with no pointers or padding leaves.
	var build func(int, []uint64) sourceNode
	build = func(i int, keys []uint64) sourceNode {
		var a sourceNode
		if len(keys) == 1 {
			s := pool[keys[0]&4095]
			a.center, a.normal = s.p, w.normals[s.face]
			d := l.Position.Subtract(s.p)
			c := min(1, a.normal.Dot(d.Normal()))
			a.brightness = .2126*float64(s.light[0]) + .7152*float64(s.light[1]) + .0722*float64(s.light[2])
			a.energy = a.brightness * (4 * math.Pi * float64(d.LengthSquared())) / (sourceLampRays * float64(c))
			if !(a.energy > 0 && a.energy < math.MaxFloat64) {
				panic("lit donor has invalid density")
			}
		} else {
			m := len(keys) / 2
			left, right := build(i+1, keys[:m]), build(i+2*m, keys[m:])
			a.energy = left.energy + right.energy
			a.brightness = left.brightness + right.brightness
			f := matrix.Float(right.energy / a.energy)
			d := right.center.Subtract(left.center)
			h := right.normal.Subtract(left.normal)
			a.center = left.center.Add(d.Scale(f))
			a.normal = left.normal.Add(h.Scale(f))
			// Diagonal position variance, scalar normal variance and
			// donor plane offsets relative to this center. Plane offsets
			// distinguish normals facing inward from normals facing out.
			a.spread = left.spread.Scale(1 - f).Add(right.spread.Scale(f)).Add(d.Multiply(d).Scale(f * (1 - f)))
			a.normalVar = (1-f)*left.normalVar + f*right.normalVar + f*(1-f)*h.LengthSquared()
			b := left.offset + left.normal.Dot(a.center.Subtract(left.center))
			c := right.offset + right.normal.Dot(a.center.Subtract(right.center))
			a.offset = (1-f)*b + f*c
			a.offsetVar = (1-f)*left.offsetVar + f*right.offsetVar + f*(1-f)*(b-c)*(b-c)
		}
		tree.nodes[i] = a
		return a
	}
	build(0, tree.keys)
	return tree
}

// Approximate the sum of pre-visibility MIS terms. Soften each positive
// cosine using its spread rather than treating a whole subtree as planar.
// At a singleton all spreads vanish and this reduces to the leaf's
// B*pC/(Nc*pC+Nl*pL). These moments are never used to discard support.
func (a *sourceNode) weight(x, n matrix.Vec3) float64 {
	d := a.center.Subtract(x)
	r2 := d.LengthSquared()
	scale := r2 + a.spread[0] + a.spread[1] + a.spread[2]
	if scale <= 0 {
		return 0
	}
	positive := func(mean, variance matrix.Float) float64 {
		return float64(max(0, mean+matrix.Sqrt(mean*mean+variance))) * .5
	}
	cx := positive(n.Dot(d), n.Multiply(n).Dot(a.spread))
	cy := positive(a.offset-a.normal.Dot(d), a.offsetVar+a.normalVar*r2)
	pc := cx * cy / (math.Pi * float64(scale) * float64(scale))
	return a.energy * pc / (1 + sourceCosines*pc*a.energy/a.brightness)
}

// A global 1/64 uniform mixture gives every lit leaf at least 1/(64*N),
// including donors under badly estimated branches. Carry the unnormalized
// spatial component down the path. Rescale u after every branch and return
// the product of the actual conditional probabilities. At most 12 levels
// and 24 node weight evaluations per draw.
func (tree *sourceTree) draw(x, n matrix.Vec3, u float64) (poolIndex int, probability float64, weightEvaluations int) {
	count := len(tree.keys)
	if count == 0 {
		return -1, 0, 0
	}
	if !(u >= 0 && u < 1) {
		panic("invalid source variate")
	}
	const uniform = 1. / 64
	floor := uniform / float64(count)
	spatial := 1. - uniform
	probability = 1
	i, base := 0, 0
	for count > 1 {
		left := count / 2
		a, b := tree.nodes[i+1].weight(x, n), tree.nodes[i+2*left].weight(x, n)
		weightEvaluations += 2
		ratio := float64(left) / float64(count)
		if a+b > 0 {
			ratio = a / (a + b)
		}
		p := (spatial*ratio + floor*float64(left)) / (spatial + floor*float64(count))
		if u < p {
			probability *= p
			u /= p
			spatial *= ratio
			count = left
			i++
		} else {
			probability *= 1 - p
			u = (u - p) / (1 - p)
			spatial *= 1 - ratio
			base += left
			count -= left
			i += 2 * left
		}
	}
	return int(tree.keys[base] & 4095), probability, weightEvaluations
}
