//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"os"
	"runtime"
	"slices"
	"sync"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
)

// Replay the exact ordered FP32 arithmetic of transfer_device.comp. This
// checks reuse against fresh preorder traversal, not against FP64 geometry.
type volumeVec = matrix.Vec3T[float32]

func volumeDot(a, b volumeVec) float32 {
	return float32(a[0]*b[0]) + float32(a[1]*b[1]) + float32(a[2]*b[2])
}

func volumeCross(a, b volumeVec) volumeVec {
	return volumeVec{
		float32(a[1]*b[2]) - float32(a[2]*b[1]),
		float32(a[2]*b[0]) - float32(a[0]*b[2]),
		float32(a[0]*b[1]) - float32(a[1]*b[0]),
	}
}

type volumeFace struct{ a, e, f volumeVec }

func (p *volumeFace) hit(o, d volumeVec) bool {
	axis := volumeCross(d, p.f)
	det := volumeDot(p.e, axis)
	if det == 0 {
		return false
	}
	inv := 1 / det
	r := o.Subtract(p.a)
	q := volumeCross(r, p.e)
	u, v := volumeDot(r, axis)*inv, volumeDot(d, q)*inv
	t := volumeDot(p.f, q) * inv
	return u >= 0 && v >= 0 && u+v <= 1 && t >= 0 && t < 1
}

type volumeNode struct {
	lo, hi   volumeVec
	next, id uint32
}

func (n *volumeNode) overlaps(o, d volumeVec) bool {
	a, b := float32(0), float32(1)
	for k := range 3 {
		lo, hi := n.lo[k]-o[k], n.hi[k]-o[k]
		if d[k] == 0 {
			if lo > 0 || hi < 0 {
				return false
			}
		} else {
			x, y := lo/d[k], hi/d[k]
			a, b = max(a, min(x, y)), min(b, max(x, y))
			if a > b {
				return false
			}
		}
	}
	return true
}

// At any time t>=0 the union of candidate segments is the point o plus
// the box [t*lo,t*hi]. Intersect all six linear constraints in one t.
func (n *volumeNode) swept(o, lo, hi volumeVec) bool {
	a, b := float32(0), float32(1)
	for k := range 3 {
		x, y := n.lo[k]-o[k], n.hi[k]-o[k]
		switch {
		case hi[k] > 0:
			a = max(a, x/hi[k])
		case hi[k] < 0:
			b = min(b, x/hi[k])
		case x > 0:
			return false
		}
		switch {
		case lo[k] > 0:
			b = min(b, y/lo[k])
		case lo[k] < 0:
			a = max(a, y/lo[k])
		case y < 0:
			return false
		}
		if a > b {
			return false
		}
	}
	return true
}

const volumeBlocked uint32 = 1 << 31
const volumeRadius = .125

type volumeMemo struct {
	center volumeVec
	status uint32
	low    [8]uint16
}

func (m *volumeMemo) store(j, id uint32) {
	m.low[j] = uint16(id)
	m.status |= (id >> 16) << (4 + j)
}
func (m *volumeMemo) node(j uint32) uint32 {
	return uint32(m.low[j]) | ((m.status>>(4+j))&1)<<16
}

type volumeTree struct {
	nodes []volumeNode
	faces []volumeFace
}
type volumeCounts struct {
	calls, blocked, renew, overflow, expired, invalid, cold, blockReuse, listReuse, listHit int
	freshBoxes, freshFaces, sweptBoxes, renewBoxes, renewFaces, cachedBoxes, cachedFaces    int
	falseLight, falseDark                                                                   int
}

func (g *volumeTree) fresh(o, d volumeVec, c *volumeCounts) bool {
	for i := uint32(0); int(i) < len(g.nodes); {
		n := &g.nodes[i]
		c.freshBoxes++
		if !n.overlaps(o, d) {
			i = n.next
			continue
		}
		i++
		if n.id != 0 {
			c.freshFaces++
			if g.faces[n.id-1].hit(o, d) {
				return true
			}
		}
	}
	return false
}
func (g *volumeTree) cached(i uint32, o, d volumeVec, c *volumeCounts) bool {
	n := &g.nodes[i]
	c.cachedBoxes++
	if !n.overlaps(o, d) {
		return false
	}
	c.cachedFaces++
	return g.faces[n.id-1].hit(o, d)
}
func (g *volumeTree) visit(m *volumeMemo, o, l volumeVec, c *volumeCounts) bool {
	d := l.Subtract(o)
	switch {
	case m.status == 0:
		c.cold++
	case m.status&volumeBlocked != 0:
		if g.cached(m.status&^volumeBlocked, o, d, c) {
			c.blockReuse++
			return true
		}
		c.invalid++
	default:
		r := l.Subtract(m.center).Abs()
		if max(r[0], r[1], r[2]) <= volumeRadius {
			c.listReuse++
			for j := uint32(0); j < (m.status&15)-1; j++ {
				i := m.node(j)
				if g.cached(i, o, d, c) {
					c.listHit++
					m.status = volumeBlocked | i
					return true
				}
			}
			return false
		}
		c.expired++
	}
	c.renew++
	m.status = 0
	var lo, hi volumeVec
	for k, x := range d {
		pad := float32(volumeRadius) + 16*0x1p-23*(1+max(x, -x))
		lo[k], hi[k] = x-pad, x+pad
	}
	count := uint32(0)
	for i := uint32(0); int(i) < len(g.nodes); {
		n := &g.nodes[i]
		c.sweptBoxes++
		if !n.swept(o, lo, hi) {
			i = n.next
			continue
		}
		at := i
		i++
		if n.id == 0 {
			continue
		}
		if count < 8 {
			m.store(count, at)
		}
		count++
		c.renewBoxes++
		if n.overlaps(o, d) {
			c.renewFaces++
			if g.faces[n.id-1].hit(o, d) {
				m.status = volumeBlocked | at
				return true
			}
		}
	}
	if count <= 8 {
		m.status |= count + 1
		m.center = l
	} else {
		c.overflow++
		m.status = 0
	}
	return false
}

func volumeConvert(v matrix.Vec3) volumeVec {
	return volumeVec{float32(v[0]), float32(v[1]), float32(v[2])}
}
func volumeActive(p, n volumeVec, l incident.Source) bool {
	d := volumeConvert(l.Position).Subtract(p)
	if volumeDot(d, n) <= 0 {
		return false
	}
	r := float32(math.Sqrt(float64(volumeDot(d, d))))
	return r > 0 && (l.ClusterRange == 0 || r < float32(l.ClusterRange)) && volumeDot(d.Scale(1/r), n) > 0
}

func TestVolumeReference(t *testing.T) {
	dir, path, input := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_PLACEMENTS"), os.Getenv("KAIJU_GI_PREPARED")
	if dir == "" || path == "" || input == "" || matrix.FloatBits != 32 {
		t.Skip("requires compact Nocturne stream and placements")
	}
	t.Setenv("KAIJU_GI_PANEL_CUT", "")
	t.Setenv("KAIJU_GI_SUBPANELS", "")
	c := newCompactFixture(t, dir, path)
	// Confirms the bytes of every unlit site, including normals, position
	// and lift, against the player stream and packer before replay.
	c.packed(t, input, "0583edd2d34ee9f58ace629f3eba7dd4a6186c49167864f7757a71aa614c573f")
	w, err := firsthit.Build(c.exchange.faces)
	if err != nil {
		t.Fatal(err)
	}
	var tree volumeTree
	load := func(p []uint32) volumeVec {
		return volumeVec{math.Float32frombits(p[0]), math.Float32frombits(p[1]), math.Float32frombits(p[2])}
	}
	for i := 0; i < len(w.Nodes); i += 8 {
		n := w.Nodes[i:]
		tree.nodes = append(tree.nodes, volumeNode{load(n), load(n[4:]), n[3], n[7]})
	}
	for i := 0; i < len(w.Faces); i += 12 {
		f := w.Faces[i:]
		a := load(f)
		tree.faces = append(tree.faces, volumeFace{a, load(f[4:]).Subtract(a), load(f[8:]).Subtract(a)})
	}
	const last = 372
	var lamps [last + 1]incident.Source
	for tick := 1; tick <= last; tick++ {
		lamps[tick], _ = visibleLamp("nocturne", tick)
		if lamps[tick].ClusterRange != 0 || lamps[tick].Constant <= 0 || lamps[tick].Linear < 0 || lamps[tick].Quadratic < 0 {
			t.Fatal("unexpected falloff")
		}
	}
	jobs := min(4, runtime.GOMAXPROCS(0))
	workers := make([][last + 1]volumeCounts, jobs)
	var wg sync.WaitGroup
	for j := range jobs {
		wg.Go(func() {
			for i := j; i < len(c.exchange.basis); i += jobs {
				q := c.exchange.basis[i]
				if c.donors[q.Face].reflectance(q.U, q.V) == (matrix.Vec3{}) {
					continue
				}
				pos, normal, lift := c.exchange.data(q)
				p, n, o := volumeConvert(pos), volumeConvert(normal), volumeConvert(pos.Add(lift))
				var m volumeMemo
				for tick := 1; tick <= last; tick++ {
					l := lamps[tick]
					if l.Radiance == (matrix.Vec3{}) || !volumeActive(p, n, l) {
						continue
					}
					x := &workers[j][tick]
					x.calls++
					light := volumeConvert(l.Position)
					want := tree.fresh(o, light.Subtract(o), x)
					got := tree.visit(&m, o, light, x)
					if want {
						x.blocked++
					}
					if want != got {
						if want {
							x.falseLight++
						} else {
							x.falseDark++
						}
					}
				}
			}
		})
	}
	wg.Wait()
	type metrics [17]int
	var motion, public, all []metrics
	var mismatches int
	t.Logf("nodes=%d entries=%d cacheBytes=%d. Index by tick. Fresh and candidate calls include the original leaf AABB test before each triangle. Swept counts separate.", len(tree.nodes), len(c.exchange.basis), 32*len(c.exchange.basis))
	t.Log("order: calls blocked renew overflow expired invalid cold blockReuse listReuse listHit freshBoxes freshFaces sweptBoxes renewBoxes renewFaces cachedBoxes cachedFaces")
	for tick := 1; tick <= last; tick++ {
		var out metrics
		var badLight, badDark int
		for i := range workers {
			m := workers[i][tick]
			a := metrics{m.calls, m.blocked, m.renew, m.overflow, m.expired, m.invalid, m.cold, m.blockReuse, m.listReuse, m.listHit, m.freshBoxes, m.freshFaces, m.sweptBoxes, m.renewBoxes, m.renewFaces, m.cachedBoxes, m.cachedFaces}
			for k, v := range a {
				out[k] += v
			}
			badLight += m.falseLight
			badDark += m.falseDark
		}
		mismatches += badLight + badDark
		if out[0] != out[2]+out[7]+out[8] || out[2] != out[4]+out[5]+out[6] {
			t.Fatal("inconsistent work", tick, out)
		}
		kind := "motion"
		switch {
		case tick == 1:
			kind = "first"
		case tick == 361:
			kind = "jump"
		case tick == 325:
			kind = "blackout"
		case out[0] == 0:
			continue
		default:
			motion = append(motion, out)
			if tick >= 10 {
				public = append(public, out)
			}
		}
		all = append(all, out)
		t.Logf("tick=%d %s %v falseLight=%d falseDark=%d", tick, kind, out, badLight, badDark)
	}
	for i, rows := range [][]metrics{motion, public, all} {
		var total, p95, peak metrics
		for k := range total {
			var values []int
			for _, r := range rows {
				total[k] += r[k]
				values = append(values, r[k])
			}
			slices.Sort(values)
			p95[k] = values[(95*len(rows)-1)/100]
			peak[k] = values[len(rows)-1]
		}
		t.Logf("%s n=%d total=%v nearestRankP95=%v peak=%v", []string{"warm powered", "public warm powered", "all updates"}[i], len(rows), total, p95, peak)
	}
	if mismatches > 0 {
		t.Fatal("incorrect visibility", mismatches)
	}
}
