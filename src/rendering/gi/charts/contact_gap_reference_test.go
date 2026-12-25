//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"kaijuengine.com/matrix"
	"math"
	"testing"
)

// TestContactGap classifies the missing floor addresses without using RGB
// to decide geometry. Coordinates are world space at the camera sample.
func TestContactGap(t *testing.T) {
	x := newTexturedIntervalFixture(t)
	l, err := BuildCompact(x.parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	faces, err := contactGeometry(x.parts, l)
	if err != nil {
		t.Fatal(err)
	}
	a, err := BuildSweptPieceAtlas(x.parts, l)
	if err != nil {
		t.Fatal(err)
	}
	c, err := FindContacts(x.parts, l)
	if err != nil {
		t.Fatal(err)
	}
	rows := make([][]uint32, len(faces))
	for _, s := range c.Segments {
		rows[s.Face] = append(rows[s.Face], s.Other)
	}
	prisms := make([]int, len(faces))
	for _, list := range [][][2]uint32{c.Ambiguous, c.Coplanar} {
		for _, p := range list {
			for k, i := range p {
				other := p[1-k]
				if cacheLiftAxis(faces[i], faces[other]) >= 0 {
					continue
				}
				prisms[i]++
				rows[i] = append(rows[i], other)
			}
		}
	}
	for _, adaptive := range []bool{false, true} {
		if err := cacheLiftContactsFor(faces, rows, prisms, adaptive); err != nil {
			t.Fatal(err)
		}
	}
	pub, err := BuildCompact(x.source, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	r := newVisibleRaster(t, x.source, pub)
	for _, tick := range []int{12, 13, 324, 361} {
		r.project(t, visibleTourView("textured", tick))
		for k, face := range r.owner {
			if face != 7 && face != 8 {
				continue
			}
			pos := r.view.origin.Add(r.view.ray(k%visibleWidth, k/visibleWidth).Scale(r.depth[k]))
			if math.Abs(math.Abs(float64(pos[0]))-1.1) > .55 || math.Abs(float64(pos[2])-1) > .55 {
				continue
			}
			q := matrix.NewVec3(pos[0], pos[1], pos[2])
			i := x.faceID[int(face)-1]
			key := a.owner(uint32(i), q, nil)
			if key != cacheUnknown && a.Rects[key].W > 0 {
				continue
			}
			ax := a.Axes[i]
			frame, err := makeCacheFrame(ax, faces[i])
			if err != nil {
				t.Fatal(err)
			}
			d := q.Subtract(ax.Origin)
			uv := cacheUV{float64(d.Dot(ax.U)), float64(d.Dot(ax.V))}
			t.Logf("tick=%d xy=%d,%d key=%d floor=%d pos=%v", tick, k%visibleWidth, k/visibleWidth, key, i, q)
			for j, v := range rows[i] {
				marker := v & (cacheLiftedFace | cacheAdaptiveFace)
				other := faces[v&^marker]
				ordinary := j < len(rows[i])-prisms[i]
				pr := frame.sweptContact(faces[i], other, marker, ordinary)
				var sides [5]float64
				outside := false
				for n, f := range pr {
					sides[n] = f.value(uv)
					outside = outside || sides[n] > 0
				}
				if !outside {
					t.Logf("other=%d ordinary=%t marker=%d sides=%.7g triangle=%v", v&^marker, ordinary, marker, sides, other.p)
				}
			}
		}
	}
}
