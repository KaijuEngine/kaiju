//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
)

// Join the CPU receiver map and the actual PNGs via the prepared file
// digest and the recorded raw RGB digests. The old and new textures share
// a camera but must never silently share the wrong prepared file.
type texturedTour struct {
	Scene, Platform string
	Preparation     struct{ Transfer int }
	Prepared        struct{ SHA256 string }
	Launches        [][]string
}

func (tour *texturedTour) read(t *testing.T, prefix string, x *texturedIntervalFixture) {
	raw, err := os.ReadFile(prefix + ".json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, tour); err != nil {
		t.Fatal(err)
	}
	if tour.Scene != "textured" || tour.Platform != "windows" || tour.Preparation.Transfer != x.profile.selector || tour.Prepared.SHA256 != x.sha || len(tour.Launches) != 2 {
		t.Fatal("mismatched textured tour and geometry")
	}
}

func (tour *texturedTour) frame(t *testing.T, prefix string, tick int, arm int) []byte {
	mode := [2]string{"off", "live"}[arm]
	file, err := os.Open(fmt.Sprintf("%s-%s-a/%03d.png", prefix, mode, tick))
	if err != nil {
		t.Fatal(err)
	}
	im, err := png.Decode(file)
	file.Close()
	if err != nil || im.Bounds().Dx() != visibleWidth || im.Bounds().Dy() != visibleHeight {
		t.Fatal("invalid capture", err)
	}
	raw := make([]byte, visibleWidth*visibleHeight*3)
	for y := range visibleHeight {
		for x := range visibleWidth {
			r, g, b, _ := im.At(x, y).RGBA()
			i := 3 * (y*visibleWidth + x)
			raw[i], raw[i+1], raw[i+2] = byte(r>>8), byte(g>>8), byte(b>>8)
		}
	}
	want := fmt.Sprintf("AFTERLIGHT_RGB tour %s %d 1280x720 1280x720 %x ", mode, tick, sha256.Sum256(raw))
	for _, line := range tour.Launches[arm] {
		if strings.HasPrefix(line, want) {
			return raw
		}
	}
	t.Fatal("image does not match player", mode, tick)
	return nil
}

// Measure the area of the largest four-connected hole. The witness is
// the first pixel in scan order within that region. Select by area only.
func texturedLargestHole(mask []bool) (size, at int) {
	var queue []int
	for i, hit := range mask {
		if !hit {
			continue
		}
		queue = append(queue[:0], i)
		mask[i] = false
		for j := 0; j < len(queue); j++ {
			p := queue[j]
			for _, k := range []int{p - visibleWidth, p + visibleWidth, p - 1, p + 1} {
				if k < 0 || k >= len(mask) || !mask[k] || matrix.Abs(k%visibleWidth-p%visibleWidth) > 1 {
					continue
				}
				mask[k] = false
				queue = append(queue, k)
			}
		}
		if len(queue) > size {
			size, at = len(queue), i
		}
	}
	return
}

// Inspect all visible floor pixels out to 55 cm from each ceramic axis,
// covering the 24 cm foot, 46 cm body and a 9 cm collar. Use the public
// mesh for camera intersections, then remap face IDs for packed lookup.
// Keep address failures distinct from empty transport and from a zero
// difference on the display. The latter alone need not imply zero light.
func TestTexturedIntervalBases(t *testing.T) {
	path, prefix := os.Getenv("KAIJU_GI_TEXTURED_INTERVAL"), os.Getenv("KAIJU_GI_TEXTURED_TOUR")
	if path == "" || prefix == "" {
		t.Skip("set KAIJU_GI_TEXTURED_INTERVAL and KAIJU_GI_TEXTURED_TOUR")
	}
	x := newTexturedIntervalFixture(t)
	x.read(t, path)
	var tour texturedTour
	tour.read(t, prefix, x)
	l, err := BuildCompact(x.source, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	r := newVisibleRaster(t, x.source, l)
	rows := make([]int, x.a.Width*x.a.Height)
	for i, at := range x.a.Taps {
		rows[at] = i + 1
	}
	var centers [2]matrix.Vec3
	for i := range centers {
		p := x.source[23+i].Positions
		lo, hi := p[0], p[0]
		for _, q := range p[1:] {
			for k := range q {
				lo[k], hi[k] = min(lo[k], q[k]), max(hi[k], q[k])
			}
		}
		centers[i] = lo.Add(hi).Scale(.5)
		centers[i][1] = lo[1]
	}
	rho := func(i int, u, v matrix.Float) matrix.Vec3 { return x.donors[i].reflectance(u, v) }
	for _, tick := range []int{11, 12, 13, 324, 361} {
		r.project(t, visibleTourView("textured", tick))
		off, live := tour.frame(t, prefix, tick, 0), tour.frame(t, prefix, tick, 1)
		query := func(k int) chartref.Query {
			p := r.view.origin.Add(r.view.ray(k%visibleWidth, k/visibleWidth).Scale(r.depth[k]))
			return chartref.Query{Face: int(r.owner[k]) - 1, Position: matrix.NewVec3(p[0], p[1], p[2])}
		}
		for id, center := range centers {
			hole := make([]bool, len(r.owner))
			zero := make([]bool, len(r.owner))
			var floor, missing, partial, empty, unchanged, both int
			for k, face := range r.owner {
				if face != 7 && face != 8 {
					continue
				}
				q := query(k)
				if q.Position.Subtract(center).LengthSquared() > .55*.55 {
					continue
				}
				floor++
				q.Face = x.faceID[q.Face]
				var support, active matrix.Float
				pieceTransferTaps(&x.a, q, func(at int, w matrix.Float) {
					if row := rows[at]; row > 0 {
						support += w
						if x.offsets[row] != x.offsets[row-1] {
							active += w
						}
					}
				})
				if support == 0 {
					missing++
					hole[k] = true
				} else if support < 1-1e-5 {
					partial++
				} else if active == 0 {
					empty++
				}
				i := 3 * k
				if off[i] == live[i] && off[i+1] == live[i+1] && off[i+2] == live[i+2] {
					unchanged++
					zero[k] = true
					if hole[k] {
						both++
					}
				}
			}
			if floor == 0 {
				t.Fatal("no floor at ceramic", tick, id)
			}
			size, at := texturedLargestHole(hole)
			display, first := texturedLargestHole(zero)
			t.Logf("selector=%d tick=%d ceramic=%d floor=%d noAddress=%d partial=%d noTerms=%d unchangedRGB=%d noAddressAndUnchanged=%d largestAddress=%d at=(%d,%d) largestRGB=%d at=(%d,%d)", x.profile.selector, tick, id, floor, missing, partial, empty, unchanged, both, size, at%visibleWidth, at/visibleWidth, display, first%visibleWidth, first/visibleWidth)
			if size > 0 {
				q := query(at)
				lamp, _ := visibleLamp("textured", tick)
				ref, err := chartref.Evaluate(x.original, []incident.Source{lamp}, rho, []chartref.Query{q}, 16384, 0xc5be3741)
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("witness face=%d P=%v refR=%.7g SE=%.4g", q.Face, q.Position, ref[0].RGB[0], ref[0].StdErr[0])
				if ref[0].RGB[0] > 5*ref[0].StdErr[0] {
					t.Errorf("missing positive floor address at tick=%d ceramic=%d", tick, id)
				}
			}
		}
	}
}
