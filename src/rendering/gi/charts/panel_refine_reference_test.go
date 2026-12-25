//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/firsthit"
)

// Four smaller patches per parent. Compare the visible projected measure
// with one ray per parent. Each child carries its own new lamp segment.
func panelCentroid(p exteriorPolygon) (contactPoint, float64) {
	var c contactPoint
	var total float64
	for i := 2; i < len(p); i++ {
		w := p[i-1].Subtract(p[0]).Cross(p[i].Subtract(p[0])).Length()
		total += w
		c = c.Add(p[0].Add(p[i-1]).Add(p[i]).Scale(w / 3))
	}
	if total > 0 {
		return c.Scale(1 / total), total * .5
	}
	return c, 0
}

func bisectPanel(t *testing.T, p exteriorPolygon) (exteriorPolygon, exteriorPolygon) {
	var axis contactPoint
	for i, v := range p {
		for _, u := range p[:i] {
			if d := v.Subtract(u); d.LengthSquared() > axis.LengthSquared() {
				axis = d
			}
		}
	}
	axis = axis.Normal()
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, v := range p {
		lo = min(lo, v.Dot(axis))
		hi = max(hi, v.Dot(axis))
	}
	_, area := panelCentroid(p)
	var a, b exteriorPolygon
	for range 20 {
		mid := (lo + hi) * .5
		a, b = exteriorSplitInto(p, exteriorPlane{axis.Scale(mid + contactTolerance), axis}, a[:0], b[:0])
		_, mass := panelCentroid(a)
		if mass < area*.5 {
			lo = mid
		} else {
			hi = mid
		}
	}
	if len(a) < 3 || len(b) < 3 {
		t.Fatal("empty child")
	}
	return a, b
}

func (e *panelExchange) refine(t *testing.T, m []firsthit.MaterialFace) {
	for i := range e.children {
		e.children[i] = &panelExchange{faces: e.faces, tree: e.tree}
	}
	for i, p := range e.poly {
		a, b := bisectPanel(t, p)
		a0, a1 := bisectPanel(t, a)
		b0, b1 := bisectPanel(t, b)
		face := e.basis[i].Face
		f := e.faces[face].P
		o := cacheWorld(f[0])
		u, v := cacheWorld(f[1]).Subtract(o), cacheWorld(f[2]).Subtract(o)
		n := u.Cross(v)
		for j, child := range []exteriorPolygon{a0, a1, b0, b1} {
			item := e.children[j]
			center, w := panelCentroid(child)
			d := center.Subtract(o)
			x, y := matrix.Float(d.Cross(v).Dot(n)/n.LengthSquared()), matrix.Float(u.Cross(d).Dot(n)/n.LengthSquared())
			if !(w > 0 && x >= 0 && y >= 0 && x+y <= 1) {
				t.Fatal("invalid child", i, j, w, x, y)
			}
			q := firsthit.Query{Face: face, U: x, V: min(y, 1-x)}
			point, normal, _ := e.data(q)
			item.positions = append(item.positions, point)
			item.normals = append(item.normals, normal)
			item.basis = append(item.basis, q)
			item.poly = append(item.poly, child)
		}
	}
	for _, c := range e.children {
		var err error
		c.field, err = e.field.AttributionDonors(c.basis, m)
		if err != nil {
			t.Fatal(err)
		}
	}
}
