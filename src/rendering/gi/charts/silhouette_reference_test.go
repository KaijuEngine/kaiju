//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"cmp"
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

type silhouetteEdge struct {
	a, b contactPoint
	f, h uint32
	kind byte // 1 paired, 2 boundary, 4 non-manifold or inconsistent winding
}

func silhouetteEdges(t *testing.T, c *compactFixture) []silhouetteEdge {
	type key [2]matrix.Vec3
	type pair struct {
		i, j     int
		reversed bool
	}
	edges := make(map[key][]pair)
	geo, err := contactGeometry(c.parts, c.layout)
	if err != nil {
		t.Fatal(err)
	}
	for i, f := range geo {
		for j, a := range f.p {
			b := f.p[(j+1)%3]
			rev := slices.Compare(a[:], b[:]) > 0
			if rev {
				a, b = b, a
			}
			k := key{a, b}
			edges[k] = append(edges[k], pair{i, j, rev})
		}
	}
	var out []silhouetteEdge
	var paired, boundary, nonmanifold, across int
	for k, p := range edges {
		e := silhouetteEdge{a: cacheWorld(k[0]), b: cacheWorld(k[1]), f: uint32(p[0].i)}
		switch {
		case len(p) == 1:
			e.kind = 2
			boundary++
		case len(p) == 2 && p[0].reversed != p[1].reversed:
			e.kind = 1
			e.h = uint32(p[1].i)
			paired++
			if geo[p[0].i].neighbor[p[0].j] == 0 {
				across++
			}
		default:
			e.kind = 4
			nonmanifold++
		}
		out = append(out, e)
	}
	t.Logf("unique=%d paired=%d acrossPlacements=%d boundary=%d nonmanifoldOrWrongWinding=%d", len(edges), paired, across, boundary, nonmanifold)
	return out
}

// For edge [A,B], light motion [P,Q], the donor y lies behind the
// edge at some moment if y=P+alpha(A-P)+beta(B-P)+gamma(Q-P),
// alpha,beta>=0, gamma<=0 and alpha+beta+gamma>=1. This is a test
// of ideal continuous geometry. Do not infer a proof for rounded rays.
type silhouettePlane struct {
	n contactPoint
	d float64
}
type silhouetteWedge [4]silhouettePlane

func silhouettePlanes(a, b, p, q contactPoint) (s silhouetteWedge, degenerate bool) {
	x, y, z := a.Subtract(p), b.Subtract(p), q.Subtract(p)
	n := x.Cross(y)
	det := n.Dot(z)
	sign := math.Copysign(1, det)
	best := 0.
	for j, v := range [4]contactPoint{y.Cross(z), z.Cross(x), n.Scale(-1), b.Subtract(a).Cross(q.Subtract(a))} {
		origin := p
		if j == 3 {
			origin = a
		}
		s[j] = silhouettePlane{v.Scale(sign), v.Dot(origin)*sign - 1e-9*v.Length()}
		best = max(best, v.Length())
	}
	if math.Abs(det) <= 1e-10*best {
		// A coplanar sweep cannot affect points outside this plane.
		// If all the points lie on one line, conservatively keep all.
		for _, v := range s {
			if v.n.Length() == best {
				s = silhouetteWedge{v, {v.n.Scale(-1), -v.d - 2e-9*best}}
				break
			}
		}
		return s, true
	}
	return s, false
}

type silhouetteNode struct {
	lo, hi          contactPoint
	next, base, end int
}
type silhouetteTree struct {
	nodes  []silhouetteNode
	index  []int
	points []contactPoint
}

func (r *silhouetteTree) build(start, end int) {
	i := len(r.nodes)
	lo := r.points[r.index[start]]
	hi := lo
	for _, j := range r.index[start:end] {
		for k, v := range r.points[j] {
			lo[k] = min(lo[k], v)
			hi[k] = max(hi[k], v)
		}
	}
	r.nodes = append(r.nodes, silhouetteNode{lo: lo, hi: hi})
	if end-start <= 8 {
		r.nodes[i].base, r.nodes[i].end = start, end
	} else {
		d := hi.Subtract(lo)
		k := 0
		if d[1] > d[k] {
			k = 1
		}
		if d[2] > d[k] {
			k = 2
		}
		slices.SortFunc(r.index[start:end], func(a, b int) int { return cmp.Compare(r.points[a][k], r.points[b][k]) })
		mid := (start + end) / 2
		r.build(start, mid)
		r.build(mid, end)
	}
	r.nodes[i].next = len(r.nodes)
}

const (
	silCalls = iota
	silNew
	silChanged
	silBlocked
	silReuse
	silExpired
	silOpen
	silActive
	silDegenerate
	silNodes
	silPoints
	silPairs
	silEvents
	silClearEvents
	silRenew
	silMiss
	silClearMiss
	silBoundaryOnly
	silNonmanifoldOnly
	silPlanes
	silMetrics
)

type silhouetteScore [silMetrics]int

func (r *silhouetteTree) visit(s silhouetteWedge, kind byte, mask []byte, stat *silhouetteScore) {
next:
	for i := 0; i < len(r.nodes); {
		stat[silNodes]++
		n := &r.nodes[i]
		for _, f := range s {
			stat[silPlanes]++
			p := n.lo
			if f.n[0] > 0 {
				p[0] = n.hi[0]
			}
			if f.n[1] > 0 {
				p[1] = n.hi[1]
			}
			if f.n[2] > 0 {
				p[2] = n.hi[2]
			}
			if p.Dot(f.n) < f.d {
				i = n.next
				continue next
			}
		}
		for _, id := range r.index[n.base:n.end] {
			stat[silPoints]++
			ok := true
			for _, f := range s {
				stat[silPlanes]++
				if r.points[id].Dot(f.n) < f.d {
					ok = false
					break
				}
			}
			if ok {
				mask[id] |= kind
				stat[silPairs]++
			}
		}
		i++
	}
}
func silhouetteFirst(g *volumeTree, o, d volumeVec) uint32 {
	for i := uint32(0); int(i) < len(g.nodes); {
		n := &g.nodes[i]
		if !n.overlaps(o, d) {
			i = n.next
			continue
		}
		if n.id != 0 && g.faces[n.id-1].hit(o, d) {
			return i + 1
		}
		i++
	}
	return 0
}

func TestSilhouetteReference(t *testing.T) {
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

	edges := silhouetteEdges(t, c)
	var spatial silhouetteTree
	type site struct {
		p, n, o volumeVec
		black   bool
	}
	sites := make([]site, len(c.exchange.basis))
	for i, q := range c.exchange.basis {
		p, n, lift := c.exchange.data(q)
		sites[i] = site{volumeConvert(p), volumeConvert(n), volumeConvert(p.Add(lift)), c.donors[q.Face].reflectance(q.U, q.V) == (matrix.Vec3{})}
		spatial.index = append(spatial.index, i)
		spatial.points = append(spatial.points, cacheWorld(p.Add(lift)))
	}
	spatial.build(0, len(sites))
	t.Log("IDs count the same lifted donor once. Grant exact event lookup and exact first blockers. The measured traversal is a fixed median donor tree with up to eight points per leaf. Ignore donor-side bias and shading costs.")
	// Tag each still-active donor by previous state, with fresh segment
	// answers for verification. On successful retest keep the same blocker.
	const (
		active     = 1
		previous   = 2
		wasBlocked = 4
		changed    = 8
	)
	var scores [last + 1]silhouetteScore
	var flags [last + 1][]byte
	var prev [last + 1]int
	old := 0
	for i := 1; i <= last; i++ {
		if lamps[i].Radiance == (matrix.Vec3{}) {
			continue
		}
		prev[i] = old
		old = i
		flags[i] = make([]byte, len(sites))
	}
	var wg sync.WaitGroup
	subs := make([][last + 1]silhouetteScore, jobs)
	for j := range jobs {
		wg.Go(func() {
			for i := j; i < len(sites); i += jobs {
				r := sites[i]
				if r.black {
					continue
				}
				var prior bool
				var blocker uint32
				for tick := 1; tick <= last; tick++ {
					if flags[tick] == nil {
						continue
					}
					lamp := lamps[tick]
					if !volumeActive(r.p, r.n, lamp) {
						prior = false
						blocker = 0
						continue
					}
					d := volumeConvert(lamp.Position).Subtract(r.o)
					first := silhouetteFirst(&tree, r.o, d)
					state := byte(active)
					s := &subs[j][tick]
					s[silCalls]++
					if !prior {
						s[silNew]++
					} else {
						state |= previous
						if (blocker == 0) != (first == 0) {
							state |= changed
							s[silChanged]++
						}
						if blocker != 0 {
							state |= wasBlocked
							s[silBlocked]++
							if tree.cached(blocker-1, r.o, d, &volumeCounts{}) {
								s[silReuse]++
								first = blocker
							} else {
								s[silExpired]++
							}
						}
					}
					flags[tick][i] = state
					blocker = first
					prior = true
				}
			}
		})
	}
	wg.Wait()
	for tick := 1; tick <= last; tick++ {
		for j := range jobs {
			for i, x := range subs[j][tick] {
				scores[tick][i] += x
			}
		}
	}
	t.Logf("tick=12 preliminary calls=%d new=%d changed=%d retested=%d retained=%d invalid=%d", scores[12][silCalls], scores[12][silNew], scores[12][silChanged], scores[12][silBlocked], scores[12][silReuse], scores[12][silExpired])
	normals := make([]contactPoint, len(tree.faces))
	origins := make([]contactPoint, len(tree.faces))
	for i, f := range c.exchange.faces {
		o := cacheWorld(f.P[0])
		origins[i] = o
		normals[i] = cacheWorld(f.P[1]).Subtract(o).Cross(cacheWorld(f.P[2]).Subtract(o)).Normal()
	}
	var crossed [last + 1]bool
	for j := range jobs {
		wg.Go(func() {
			signs := make([]int8, len(tree.faces))
			mask := make([]byte, len(sites))
			for tick := j + 1; tick <= last; tick += jobs {
				if prev[tick] == 0 {
					continue
				}
				clear(mask)
				s := &scores[tick]
				p, q := cacheWorld(lamps[prev[tick]].Position), cacheWorld(lamps[tick].Position)
				source := volumeConvert(lamps[prev[tick]].Position)
				crossed[tick] = tree.fresh(source, volumeConvert(lamps[tick].Position).Subtract(source), &volumeCounts{})
				for i, n := range normals {
					a, b := n.Dot(p.Subtract(origins[i])), n.Dot(q.Subtract(origins[i]))
					signs[i] = 0
					if min(a, b) > 1e-9 {
						signs[i] = 1
					}
					if max(a, b) < -1e-9 {
						signs[i] = -1
					}
				}
				for _, e := range edges {
					if e.kind == 1 {
						if signs[e.f]*signs[e.h] > 0 {
							continue
						}
					} else {
						s[silOpen]++
					}
					s[silActive]++
					v, deg := silhouettePlanes(e.a, e.b, p, q)
					if deg {
						s[silDegenerate]++
					}
					spatial.visit(v, e.kind, mask, s)
				}
				for i, v := range flags[tick] {
					if v&previous == 0 {
						continue
					}
					event := mask[i] != 0 || crossed[tick]
					if event {
						s[silEvents]++
						if v&wasBlocked == 0 {
							s[silClearEvents]++
						}
					}
					if v&changed == 0 {
						continue
					}
					if !event {
						s[silMiss]++
						if v&wasBlocked == 0 {
							s[silClearMiss]++
						}
					}
					if mask[i] == 2 {
						s[silBoundaryOnly]++
					}
					if mask[i] == 4 {
						s[silNonmanifoldOnly]++
					}
				}
				s[silRenew] = s[silNew] + s[silExpired] + s[silClearEvents]
			}
		})
	}
	wg.Wait()
	t.Log("order: calls new changes BOTH blockedPrevious retained invalid openEdges activeEdges degenerate boxes points pairs affected clearAffected renew missed missedFromClear changedBoundaryOnly changedNonManifoldOnly planeTests (changes BOTH means change in either direction)")
	var rows []silhouetteScore
	var totals, peak, p95 silhouetteScore
	for tick := 1; tick <= last; tick++ {
		if flags[tick] == nil {
			continue
		}
		if tick == 1 {
			scores[tick][silRenew] = scores[tick][silNew]
		}
		t.Logf("tick=%d from=%d lampCross=%t %v", tick, prev[tick], crossed[tick], scores[tick])
		if tick != 1 && tick != 361 {
			rows = append(rows, scores[tick])
		}
	}
	for k := range totals {
		var vals []int
		for _, r := range rows {
			totals[k] += r[k]
			vals = append(vals, r[k])
		}
		slices.Sort(vals)
		p95[k], peak[k] = vals[(95*len(rows)-1)/100], vals[len(rows)-1]
	}
	t.Logf("warm powered n=%d total=%v nearestRankP95=%v peak=%v", len(rows), totals, p95, peak)
}
