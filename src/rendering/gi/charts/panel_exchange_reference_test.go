//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"os"
	"slices"
	"sync"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// Integrate the projected area on the unit hemisphere by summing the
// oriented great-circle arcs. Clip to the receiver's horizon first.
// The incoming polygon winds toward the observer, hence the minus sign.
func panelFactor(poly exteriorPolygon, eye, n contactPoint) float64 {
	var first, last contactPoint
	count := 0
	total := 0.
	arc := func(a, b contactPoint) float64 {
		u := a.Cross(b)
		s := math.Sqrt(u.Dot(u))
		if s == 0 {
			return 0
		}
		return u.Dot(n) * math.Atan2(s, a.Dot(b)) / s
	}
	emit := func(p contactPoint) {
		if count == 0 {
			first = p
		} else {
			total += arc(last, p)
		}
		count++
		last = p
	}
	a := poly[len(poly)-1].Subtract(eye)
	da := a.Dot(n)
	for _, corner := range poly {
		b := corner.Subtract(eye)
		db := b.Dot(n)
		if da*db < 0 {
			emit(a.Add(b.Subtract(a).Scale(da / (da - db))))
		}
		if db >= 0 {
			emit(b)
		}
		a, da = b, db
	}
	if count < 3 {
		return 0
	}
	return max(0, -(total+arc(last, first))/(2*math.Pi))
}

func TestPanelFactor(t *testing.T) {
	x, y, z := contactPoint{1, 0, 0}, contactPoint{0, 1, 0}, contactPoint{0, 0, 1}
	for _, c := range []struct {
		p    exteriorPolygon
		want float64
	}{
		{exteriorPolygon{x, z, y}, .25},
		{exteriorPolygon{x, y, z}, 0},
		{exteriorPolygon{x, y, z.Scale(-1)}, 0},
		{exteriorPolygon{x, z, y.Subtract(z)}, .25},
	} {
		if got := panelFactor(c.p, contactPoint{}, z); math.Abs(got-c.want) > 1e-12 {
			t.Fatal(c.p, got, c.want)
		}
	}
}

type panelExchange struct {
	faces              []incident.Triangle
	poly               []exteriorPolygon
	basis              []firsthit.Query
	positions, normals []matrix.Vec3
	field, black       *firsthit.Transfer
	tree               *tinybvh.BVH
	children           [4]*panelExchange
	kernel             *panelKernel
	pack               *panelPackets
	paged              bool
	dense              []matrix.Vec3
}

func (e *panelExchange) data(q firsthit.Query) (p, n, lift matrix.Vec3) {
	f := e.faces[q.Face].P
	u, v := f[1].Subtract(f[0]), f[2].Subtract(f[0])
	n = u.Cross(v).Normal()
	ext := matrix.Vec3Max(f[0].Abs(), f[1].Abs(), f[2].Abs())
	return f[0].Add(u.Scale(q.U)).Add(v.Scale(q.V)), n, n.Scale(max(1e-6, 16*0x1p-23*n.Abs().Dot(ext)))
}

func newPanelExchange(t *testing.T, parts []Placement, l Layout, faces []incident.Triangle, donors []visibleDonor) *panelExchange {
	e := &panelExchange{faces: faces}
	basis, _, err := visitPieceDonors(parts, l, 65535, true, func(p exteriorPolygon) { e.poly = append(e.poly, slices.Clone(p)) })
	if err != nil || len(e.poly) != len(basis) {
		t.Fatal(err)
	}
	e.basis = basis
	for _, q := range basis {
		p, n, _ := e.data(q)
		e.positions = append(e.positions, p)
		e.normals = append(e.normals, n)
	}
	var v []matrix.Vec3
	for _, face := range faces {
		v = append(v, face.P[:]...)
	}
	e.tree, err = tinybvh.New(v, nil, tinybvh.Options{Layout: tinybvh.Wide8, Workers: 4})
	if err != nil {
		t.Fatal(err)
	}
	m := firstMaterials(donors)
	base, err := firsthit.NewPieceTransfer(faces, m, basis[:1], basis)
	if err != nil {
		t.Fatal(err)
	}
	e.field, err = base.AttributionDonors(basis, m)
	if err != nil {
		t.Fatal(err)
	}
	if cut := os.Getenv("KAIJU_GI_PANEL_CUT"); cut == "kernel" || cut == "shifted" {
		e.kernel = e.buildKernel(parts, cut == "shifted")
	}
	e.paged = os.Getenv("KAIJU_GI_PANEL_CUT") == "paged"
	if cut := os.Getenv("KAIJU_GI_PANEL_CUT"); cut == "packet" || cut == "interleave" || e.paged {
		e.pack = e.packets(parts, cut == "interleave")
	}
	if os.Getenv("KAIJU_GI_SUBPANELS") == "1" {
		e.refine(t, m)
	}
	return e
}

func (e *panelExchange) signals(t *testing.T, lamp incident.Source, black []visibleDonor) []matrix.Vec3 {
	_, _, err := e.field.Update([]incident.Source{lamp})
	if err != nil {
		t.Fatal(err)
	}
	light := e.field.AttributionSignals()
	if black != nil {
		if e.black == nil {
			e.black, err = e.field.AttributionDonors(e.basis, firstMaterials(black))
			if err != nil {
				t.Fatal(err)
			}
		}
		_, _, err = e.black.Update([]incident.Source{lamp})
		if err != nil {
			t.Fatal(err)
		}
		light = slices.Clone(light)
		for i, v := range e.black.AttributionSignals() {
			light[i] = light[i].Subtract(v)
		}
	}
	return light
}

func (e *panelExchange) integrate(t *testing.T, qs []firsthit.Query, lamp incident.Source, black []visibleDonor) []chartref.Estimate {
	light := e.signals(t, lamp, black)
	var sub [4][]matrix.Vec3
	var overCredit, underCredit [4]float64
	var relit, held [4]float64
	if e.children[0] != nil {
		for i, c := range e.children {
			sub[i] = c.signals(t, lamp, black)
		}
	}
	out := make([]chartref.Estimate, len(qs))
	mass := make([]float64, len(qs))
	var wg sync.WaitGroup
	var links [4]int
	for k := range links {
		wg.Go(func() {
			for i := k; i < len(qs); i += len(links) {
				p, n, lift := e.data(qs[i])
				o := p.Add(lift)
				var rgb contactPoint
				for j, q := range e.basis {
					if q.Face == qs[i].Face {
						continue
					}
					weight := func(x *panelExchange) (float64, bool) {
						d := x.positions[j].Subtract(o)
						if n.Dot(d) <= 0 || x.normals[j].Dot(d) >= 0 {
							return 0, false
						}
						hit, ok := x.tree.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: 1.0001})
						if !ok || hit.Prim != q.Face {
							return 0, false
						}
						return panelFactor(x.poly[j], cacheWorld(o), cacheWorld(n)), true
					}
					w, seen := weight(e)
					if e.children[0] != nil {
						for z, c := range e.children {
							cw, cs := weight(c)
							if cs != seen {
								if seen {
									overCredit[k] += panelFactor(c.poly[j], cacheWorld(o), cacheWorld(n))
								} else {
									underCredit[k] += cw
								}
							}
							if cw == 0 {
								continue
							}
							links[k]++
							mass[i] += cw
							rgb = rgb.Add(cacheWorld(sub[z][j]).Scale(cw))
							held[k] += float64(light[j][1]) * cw
							relit[k] += float64(sub[z][j][1]) * cw
						}
						continue
					}
					if w == 0 {
						continue
					}
					links[k]++
					mass[i] += w
					rgb = rgb.Add(cacheWorld(light[j]).Scale(w))
				}
				rgb = rgb.Scale(1 / max(1, mass[i]))
				out[i].RGB = matrix.NewVec3(rgb[0], rgb[1], rgb[2])
			}
		})
	}
	wg.Wait()
	if e.children[0] != nil {
		sum := func(a [4]float64) float64 { return a[0] + a[1] + a[2] + a[3] }
		t.Logf("raw mass per row credited incorrectly %.8g lost %.8g, diagnostic G sum using parent color %.8g using child %.8g", sum(overCredit)/float64(len(qs)), sum(underCredit)/float64(len(qs)), sum(held), sum(relit))
	}
	over, excess := 0, 0.
	for _, x := range mass {
		if x > 1 {
			over++
			excess += x - 1
		}
		if math.IsNaN(x) || math.IsInf(x, 0) {
			t.Fatal("invalid factor")
		}
	}
	t.Logf("projected rows=%d links=%d over=%d raw excess=%g max mass=%g", len(qs), links[0]+links[1]+links[2]+links[3], over, excess, slices.Max(mass))
	return out
}
