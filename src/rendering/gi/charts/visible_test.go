// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"cmp"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

const (
	visibleSiteLimit = 32768
	visibleWidth     = 1280
	visibleHeight    = 720
)

// Keep the original placement-expanded face ID from the independent
// first-hit control. Zero is background. No chart ID enters the key.
type visibleFrame struct {
	view  demandView
	owner []uint32
	depth []float64 // independent FP64 reference, not a proposed GPU attachment
	hits  int
}

func visibleEye(name string) demandView {
	position := contactPoint{0, 1.55, 3.5}
	pitch, fov := -8., 60.
	if name == "nocturne" {
		position = contactPoint{0, 1.65, 4.9}
		pitch, fov = -11.481992, 55
	}
	s, c := math.Sincos(pitch * math.Pi / 180)
	return demandView{position, contactPoint{1, 0, 0}, contactPoint{0, -c, -s}, contactPoint{0, s, -c},
		visibleWidth, visibleHeight, 360 / math.Tan(fov*math.Pi/360), .05, 40}
}

func visibleCapture(t *testing.T, parts []Placement, l Layout, view demandView) visibleFrame {
	n := view.width * view.height
	f := visibleFrame{view: view, owner: make([]uint32, n), depth: make([]float64, n)}
	probeDemand(t, parts, l, []demandView{view}, func(h demandHit) {
		i := h.Y*view.width + h.X
		if f.owner[i] != 0 {
			t.Fatal("duplicate ownership")
		}
		f.owner[i], f.depth[i] = h.Face+1, h.Depth
		f.hits++
	})
	return f
}

type visibleDemand struct {
	tiles, hits, sites, singletons, peak int
}

func (f visibleFrame) count(t *testing.T, size int, visit func(face uint32, pixels []int) int) visibleDemand {
	if size != 8 && size != 16 {
		t.Fatal("unsupported tile size")
	}
	var stats visibleDemand
	var order [16 * 16]int
	w, h := f.view.width, f.view.height
	for y := 0; y < h; y += size {
		for x := 0; x < w; x += size {
			row := order[:0]
			for j := y; j < min(y+size, h); j++ {
				for i := x; i < min(x+size, w); i++ {
					if f.owner[j*w+i] != 0 {
						row = append(row, j*w+i)
					}
				}
			}
			if len(row) == 0 {
				continue
			}
			stats.tiles++
			stats.hits += len(row)
			slices.SortFunc(row, func(i, j int) int { return cmp.Or(cmp.Compare(f.owner[i], f.owner[j]), cmp.Compare(i, j)) })
			count := 0
			for len(row) > 0 {
				n := 1
				for n < len(row) && f.owner[row[0]] == f.owner[row[n]] {
					n++
				}
				if n == 1 {
					stats.singletons++
				}
				if visit != nil {
					count += visit(f.owner[row[0]]-1, row[:n:n])
				} else {
					count++
				}
				row = row[n:]
			}
			stats.sites += count
			stats.peak = max(stats.peak, count)
		}
	}
	if stats.hits != f.hits {
		t.Fatal("lost first hits", stats)
	}
	return stats
}

func visibleParts(t *testing.T, dir, name string) []Placement {
	file := name
	if name == "gallery" {
		file = "textured"
	}
	raw, err := os.ReadFile(filepath.Join(dir, file+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Objects []struct {
			Placement
			Name        string
			Translation matrix.Vec3
		}
	}
	if err = json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	var parts []Placement
	for _, o := range data.Objects {
		// The room in the textured fixture contains the same 23 placements.
		if name == "gallery" && (o.Name == "Stock ceramic" || o.Name == "Studio ceramic") {
			continue
		}
		for i, p := range o.Positions {
			o.Positions[i] = p.Add(o.Translation)
		}
		parts = append(parts, o.Placement)
	}
	return parts
}

func TestVisibleSaved(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" {
		t.Skip("set KAIJU_GI_CHART_INPUT to the saved fixture directory")
	}
	for _, name := range []string{"gallery", "ceramic", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			frame := visibleCapture(t, parts, l, visibleEye(name))
			if frame.hits == 0 || name == "nocturne" && frame.hits != 741774 {
				t.Fatal("unexpected ownership count", frame.hits)
			}
			for _, size := range []int{8, 16} {
				s := frame.count(t, size, nil)
				t.Logf("idle %dpx: %d placements %d faces, %d hits in %d tiles, %d tile-face pairs (headroom %d), %d singletons, peak %d. R32 + D32 + 48B/site + 8B/site = %d B before geometry and slots", size, len(parts), len(l.FaceChart), s.hits, s.tiles, s.sites, visibleSiteLimit-s.sites, s.singletons, s.peak, 8*len(frame.owner)+56*s.sites)
				if size == 16 && s.sites <= visibleSiteLimit {
					checkVisibleSupport(t, parts, l, frame, size)
				}
			}
		})
	}
}
