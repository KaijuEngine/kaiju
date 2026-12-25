// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"cmp"
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// TestCacheShare prices a single shared anchor for each entire resident leaf.
// A set of mutually incompatible leaves gives a lower bound, even allowing
// arbitrary anchor positions and ignoring blockers and bends within a chart.
// Visibility and positive lighting are deliberately not inferred from area.
func TestCacheShare(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chartcheck inputs")
	}
	parts := visibleParts(t, dir, "nocturne")
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	r, axes, base := cacheFixture(t, parts, l)
	faces, err := contactGeometry(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 14 || len(faces) != 36308 || len(r.Faces) != 227463 {
		t.Fatal("unexpected Nocturne fixture", len(parts), len(faces), len(r.Faces))
	}

	// Reconstruct the actual clipped cells. Use only interior points that
	// round-trip to this leaf under the existing FP32 address calculation.
	witness := make([][]contactPoint, len(r.Faces))
	for i, a := range axes {
		frame, err := makeCacheFrame(a, faces[i])
		if err != nil {
			t.Fatal(err)
		}
		var visit func(uint32, cachePoly)
		visit = func(k uint32, p cachePoly) {
			if k == cacheUnknown {
				return
			}
			if k&cacheBranch != 0 {
				node := r.Nodes[k&^cacheBranch:]
				line := cacheLine{math.Float32frombits(node[0]), math.Float32frombits(node[1]), math.Float32frombits(node[2])}
				visit(node[3], p.clip(line, true))
				visit(node[4], p.clip(line, false))
				return
			}
			if p.n < 3 || r.Faces[k] != uint32(i) || r.locate(t, a, base[i], r.Anchors[k]) != k {
				t.Fatal("invalid leaf", k)
			}
			witness[k] = append(witness[k], cacheWorld(r.Anchors[k]))
			var center cacheUV
			for _, q := range p.points[:p.n] {
				center = center.Add(q)
			}
			center = center.Scale(1 / float64(p.n))
			for _, q := range p.points[:p.n] {
				uv := q.Scale(.98).Add(center.Scale(.02))
				w := frame.o.Add(frame.u.Scale(uv[0])).Add(frame.v.Scale(uv[1]))
				if r.locate(t, a, base[i], matrix.NewVec3(w[0], w[1], w[2])) == k {
					witness[k] = append(witness[k], w)
				}
			}
		}
		for y := range a.Rows {
			row := frame.triangle.clip(cacheLine{0, 1, -float32(y)}, false)
			row = row.clip(cacheLine{0, 1, -float32(y + 1)}, true)
			for x := range a.Cols {
				cell := row.clip(cacheLine{1, 0, -float32(x)}, false)
				cell = cell.clip(cacheLine{1, 0, -float32(x + 1)}, true)
				visit(r.Roots[base[i]+y*a.Cols+x], cell)
			}
		}
	}

	// If even one pair exceeds twice the allowed radius, the triangle
	// inequality rules out a common anchor. Include the controls' tolerance
	// and another 0.1 mm for the packed coordinates. Larger leaves first
	// helps find a large incompatible set without needing an optimum.
	const diameter = 2*.2501 + .0001
	apart := func(a, b uint32) bool {
		for _, p := range witness[a] {
			for _, q := range witness[b] {
				if p.Subtract(q).LengthSquared() > diameter*diameter {
					return true
				}
			}
		}
		return false
	}
	order := make([]uint32, len(witness))
	span := make([]float64, len(witness))
	for i, points := range witness {
		if len(points) == 0 {
			t.Fatal("unreachable leaf", i)
		}
		order[i] = uint32(i)
		for j, p := range points {
			for _, q := range points[:j] {
				span[i] = max(span[i], p.Subtract(q).LengthSquared())
			}
		}
	}
	slices.SortFunc(order, func(a, b uint32) int {
		return cmp.Or(cmp.Compare(span[b], span[a]), cmp.Compare(a, b))
	})
	chosen := make([][]uint32, len(l.Charts))
	count, charts := 0, 0
next:
	for _, k := range order {
		c := l.FaceChart[r.Faces[k]]
		for _, prior := range chosen[c] {
			if !apart(k, prior) {
				continue next
			}
		}
		if len(chosen[c]) == 0 {
			charts++
		}
		chosen[c] = append(chosen[c], k)
		count++
	}
	const capRows = 32768
	t.Logf("%d contributing charts, at least %d anchors for %d leaves, compression at most %.3f:1 vs %.3f:1 required, excess over cap %d",
		charts, count, len(order), float64(len(order))/float64(count), float64(len(order))/capRows, count-capRows)
}
