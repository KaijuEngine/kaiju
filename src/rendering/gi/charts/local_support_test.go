// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
)

// Estimate a one-sided linear light mesh before welding. Count each distinct
// original chart corner once except at cuts, where both sides need values.
// The subdivisions inside a large piece and rendering attributes are additional.
func checkLocalSupport(t *testing.T, parts []Placement, l Layout) {
	corners, err := Addresses(parts, l, 512, 256)
	if err != nil {
		t.Fatal(err)
	}
	cuts, err := FindContacts(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	rows := make([][]Contact, len(l.FaceChart))
	for _, c := range cuts.Segments {
		rows[c.Face] = append(rows[c.Face], c)
	}
	type key struct {
		chart uint32
		p     matrix.Vec2
	}
	shared := map[key]bool{}
	var triangles, fragments, conflicts, flips, edgeSamples, cutFaces, extra int
	var worst float64
	var idx []int
	for j, part := range parts {
		for range len(part.Indices) / 3 {
			idx = append(idx, j)
		}
	}
	split := make([][4]int, len(parts))
	faces, err := contactGeometry(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	for face, id := range l.FaceChart {
		v := []matrix.Vec2{corners[3*face].Texel, corners[3*face+1].Texel, corners[3*face+2].Texel}
		a := projectedArea(v)
		var d domainTest
		d.split(t, domainPiece{id, []domainPolygon{{face, v}}, rows[face]}, 0)
		sum := 0.
		if len(d.pieces) > 1 {
			cutFaces++
			extra += len(d.pieces) - 1
			self, cross := false, false
			for _, c := range rows[face] {
				p, _ := intersectFaces(faces[face], faces[c.Other])
				count := 0
				for _, r := range p.points {
					for _, s := range faces[face].p {
						if r == (contactPoint{float64(s[0]), float64(s[1]), float64(s[2])}) {
							count++
						}
					}
				}
				if count == 2 {
					continue
				}
				if idx[face] != idx[c.Other] {
					cross = true
				} else {
					self = true
				}
			}
			k := 0
			if self {
				k++
			}
			if cross {
				k += 2
			}
			split[idx[face]][k]++
		}
		for _, piece := range d.pieces {
			for _, p := range piece.polygons {
				fragments++
				triangles += len(p.points) - 2
				u := projectedArea(p.points)
				if a*u <= 0 {
					flips++
				}
				sum += u
				for k, q := range p.points {
					// Each edge longer than one texel needs intermediate
					// support to meet the density target. Report before weld.
					next := p.points[(k+1)%len(p.points)]
					edgeSamples += max(0, int(math.Ceil(float64(next.Subtract(q).Length())-1e-5))-1)
					contact := false
					for _, c := range rows[face] {
						if math.Abs(domainDistance(c, q)) < .00005 {
							contact = true
							break
						}
					}
					if contact {
						conflicts++
					} else {
						shared[key{id, q}] = true
					}
				}
			}
		}
		worst = max(worst, math.Abs(sum/a-1))
	}
	t.Logf("cuts by mesh [edge, self, other, both] %v", split)
	t.Logf("local support: %d faces, %d cut, %d pieces (+%d), %d triangles, %d common + %d contact corners, %d interior edge samples before weld, %d flips, worst relative area error %.8g", len(rows), cutFaces, fragments, extra, triangles, len(shared), conflicts, edgeSamples, flips, worst)
}
