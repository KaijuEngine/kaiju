// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestCenterTriangle(t *testing.T) {
	tri := Placement{Positions: []matrix.Vec3{{0, 0, 2}, {1, 0, 2.25}, {0, 1, 2.5}}, Indices: []uint32{0, 1, 2}}
	back := tri
	back.Indices = []uint32{2, 1, 0}
	parts := []Placement{tri, back}
	l, err := BuildCompact(parts, 16, 16, 4)
	if err != nil {
		t.Fatal(err)
	}
	for _, extend := range []bool{false, true} {
		m, err := MapCenters(parts, l, 16, 16, extend)
		if err != nil {
			t.Fatal(err)
		}
		if m.Valid != 30 || m.Outside != 20 || m.Ambiguous != 0 || m.Shared != 0 || extend && m.Extended != 20 || !extend && m.Extended != 0 {
			t.Fatal("triangle counts", m.Valid, m.Outside, m.Extended, m.Ambiguous)
		}
		for i, c := range l.Charts {
			center := m.Sites[(c.Y+1)*16+c.X+1]
			want := matrix.Vec3{.5, .25, .25}
			if i == 1 {
				want = matrix.Vec3{.25, .25, .5}
			}
			if !center.Valid || center.Placement != uint32(i) || center.Face != uint32(i) || center.Weights != want ||
				center.Position != (matrix.Vec3{.25, .25, 2.1875}) || center.Distance != 0 {
				t.Fatal("wrong triangle source", center)
			}
			out := m.Sites[(c.Y+4)*16+c.X+4]
			if out.Valid || out.Extended != extend || out.Placement != uint32(i) ||
				!extend && out.Face != ^uint32(0) || extend && (out.Face != uint32(i) || out.Position != (matrix.Vec3{.5, .5, 2.375}) ||
				math.Abs(float64(out.Distance)-math.Sqrt(8)) > 1e-6) {
				t.Fatal("outside extension", out)
			}
		}
	}
}

func TestCenterHole(t *testing.T) {
	var ring []isolationQuad
	for x := matrix.Float(0); x < 3; x++ {
		for y := matrix.Float(0); y < 3; y++ {
			if x != 1 || y != 1 {
				ring = append(ring, isolationQuad{matrix.Vec3{x, y, 0}, matrix.Vec3{x + 1, y, 0}, matrix.Vec3{x, y + 1, 0}})
			}
		}
	}
	// Another placement fills the gap in projection. A query on the
	// ring cannot use it. Four equally close edges give no unique owner.
	fill := isolationQuad{matrix.Vec3{1, 1, .01}, matrix.Vec3{2, 1, .01}, matrix.Vec3{1, 2, .01}}
	parts := []Placement{isolationPlacement(ring...), isolationPlacement(fill)}
	l, err := BuildCompact(parts, 16, 16, 2)
	if err != nil || len(l.Charts) != 2 {
		t.Fatal("bad ring fixture", err)
	}
	m, err := MapCenters(parts, l, 16, 16, true)
	if err != nil {
		t.Fatal(err)
	}
	c := l.Charts[0]
	hole := m.Sites[(c.Y+3)*16+c.X+3]
	if m.Valid != 57 || m.Outside != 1 || m.Ambiguous != 1 || !hole.Ambiguous || hole.Valid || hole.Extended || hole.Face != ^uint32(0) || hole.Placement != 0 {
		t.Fatal("hole bridged", hole, m.Valid, m.Outside, m.Ambiguous)
	}
	edge := m.Sites[(c.Y+1)*16+c.X+1]
	if !edge.Valid || edge.Face != 0 || m.Shared == 0 {
		t.Fatal("lost welded tie", edge, m.Shared)
	}
	again, err := MapCenters(parts, l, 16, 16, true)
	if err != nil || !slices.Equal(again.Sites, m.Sites) {
		t.Fatal("unstable ownership", err)
	}
}

func TestCenterRejectsConflict(t *testing.T) {
	p := Placement{Positions: []matrix.Vec3{{}, {1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {1, 0, 1}, {0, 1, 1}}, Indices: []uint32{0, 1, 2, 3, 4, 5}}
	parts := []Placement{p}
	l, err := BuildCompact(parts, 16, 16, 2)
	if err != nil {
		t.Fatal(err)
	}
	// Force different depths to the same atlas coordinates. An ordinary
	// builder would separate them, even though both winding signs agree.
	l.Charts = l.Charts[:1]
	l.FaceChart[1] = 0
	m, err := MapCenters(parts, l, 16, 16, false)
	if err != nil || m.Valid != 0 || m.Ambiguous != 6 || m.Outside != 3 {
		t.Fatal("accepted overlapping depths", m.Valid, m.Ambiguous, m.Outside, err)
	}
	if bad, err := MapCenters(parts, l, 512, 512, false); err == nil || bad.Sites != nil {
		t.Fatal("atlas cap")
	}
	l.Gutter = 1
	if bad, err := MapCenters(parts, l, 16, 16, false); err == nil || bad.Sites != nil {
		t.Fatal("padded layout accepted")
	}
}

func TestCenterBudget(t *testing.T) {
	// A continuous, valid sheet of 65 quads spans a 512 x 256 chart.
	// A brute force scan of 130 faces at every center exceeds 2^24.
	var quads []isolationQuad
	for i := range 65 {
		x0, x1 := matrix.Float(i*511)/65, matrix.Float((i+1)*511)/65
		quads = append(quads, isolationQuad{matrix.Vec3{x0, 0, 0}, matrix.Vec3{x1, 0, 0}, matrix.Vec3{x0, 255, 0}})
	}
	parts := []Placement{isolationPlacement(quads...)}
	l, err := BuildCompact(parts, 512, 256, 1)
	if err != nil || len(l.Charts) != 1 {
		t.Fatal("invalid sheet", err)
	}
	if m, err := MapCenters(parts, l, 512, 256, true); err == nil || m.Sites != nil {
		t.Fatal("expected bounded failure without partial results")
	}
}

func TestSavedCenters(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" {
		t.Skip("set KAIJU_GI_CHART_INPUT to chartcheck.py outputs")
	}
	for _, name := range []string{"ceramic", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(dir, name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var scene struct {
				Objects []struct {
					Placement
					Translation matrix.Vec3
				}
			}
			if err = json.Unmarshal(data, &scene); err != nil {
				t.Fatal(err)
			}
			parts := make([]Placement, len(scene.Objects))
			var base []int
			face := 0
			for i, obj := range scene.Objects {
				for j, p := range obj.Positions {
					obj.Positions[j] = p.Add(obj.Translation)
				}
				parts[i] = obj.Placement
				base = append(base, face)
				face += len(obj.Indices) / 3
			}
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			sites, err := MapCenters(parts, l, 512, 256, true)
			if err != nil {
				t.Fatal(err)
			}
			corners, err := Addresses(parts, l, 512, 256)
			if err != nil {
				t.Fatal(err)
			}
			covered := make([]bool, face)
			var longest float64
			total := 0
			for i, s := range sites.Sites {
				if s.Chart == ^uint32(0) {
					continue
				}
				total++
				if s.Ambiguous {
					if s.Valid || s.Extended || s.Face != ^uint32(0) {
						t.Fatal("ambiguous site exposed", s)
					}
					continue
				}
				if s.Valid == s.Extended || l.FaceChart[s.Face] != s.Chart {
					t.Fatal("invalid owner", s)
				}
				obj := parts[s.Placement]
				start := 3 * (int(s.Face) - base[s.Placement])
				if start < 0 || start+3 > len(obj.Indices) {
					t.Fatal("cross-placement tap", s)
				}
				var pos matrix.Vec3
				var x, y, sum float64
				for k, w := range s.Weights {
					if !(w >= 0 && w <= 1) {
						t.Fatal("invalid weight", s)
					}
					pos = pos.Add(obj.Positions[obj.Indices[start+k]].Scale(w))
					p := corners[3*int(s.Face)+k].Texel
					x += float64(w) * float64(p[0])
					y += float64(w) * float64(p[1])
					sum += float64(w)
				}
				d := math.Hypot(x-(float64(i%512)+.5), y-(float64(i/512)+.5))
				if math.Abs(sum-1) > 1e-6 || math.Abs(d-float64(s.Distance)) > 1e-4 || pos != s.Position || s.Valid && s.Distance != 0 {
					t.Fatal("reverse projection mismatch", s, d, sum)
				}
				if s.Valid {
					covered[s.Face] = true
				} else {
					longest = max(longest, d)
				}
			}
			missing := 0
			for _, ok := range covered {
				if !ok {
					missing++
				}
			}
			t.Logf("%d centers, %d valid (%d on shared edges/vertices), %d outside, %d extended, %d ambiguous, longest extension %.5g texels, %d/%d faces never selected as a direct owner", total, sites.Valid, sites.Shared, sites.Outside, sites.Extended, sites.Ambiguous, longest, missing, face)
			if total != sites.Valid+sites.Extended+sites.Ambiguous || sites.Valid == 0 {
				t.Fatal("lost center coverage")
			}
		})
	}
}
