// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"encoding/json"
	"math"
	"math/bits"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// Linear first-bounce attribution for verify/visible_donor.py. At a fixed
// receiver all unchanged first hits cancel with common random numbers.
// Trace the difference of the two donor reflectances with all original
// triangles still present for primary, indirect and shadow occlusion.
type reflectorWorld struct {
	*areaWorld
	names []string
	black []visibleDonor
}

func newReflectorWorld(t *testing.T, dir string) *reflectorWorld {
	parts := visibleParts(t, dir, "gallery")
	faces, donors := visibleDonors(t, dir, "gallery", parts)
	w := &reflectorWorld{areaWorld: newAreaWorld(t, faces, donors), black: slices.Clone(donors)}
	data, err := os.ReadFile(filepath.Join(dir, "textured.json"))
	if err != nil {
		t.Fatal(err)
	}
	var scene struct{ Objects []struct{ Name string } }
	if err := json.Unmarshal(data, &scene); err != nil {
		t.Fatal(err)
	}
	var changed, recess int
	for i, part := range parts {
		name := scene.Objects[i].Name
		for range len(part.Indices) / 3 {
			id := len(w.names)
			w.names = append(w.names, name)
			switch name {
			case "Vermilion":
				w.black[id].tint = matrix.Vec3{}
				changed++
			case "Recess":
				recess++
			}
		}
	}
	if len(w.names) != 276 || changed != 12 || recess != 12 {
		t.Fatal("unexpected Gallery donor or recess")
	}
	return w
}

func (w *reflectorWorld) delta(id int, u, v matrix.Float) matrix.Vec3 {
	if w.names[id] != "Vermilion" {
		return matrix.Vec3{}
	}
	return w.rho(id, u, v).Subtract(w.black[id].reflectance(u, v))
}

// Use the independent film verifier's FP64 camera and inclusive receiver
// rectangle. Select the first real triangle before thinning the patch.
func (w *reflectorWorld) patch(t *testing.T, tick, expected int, lamp incident.Source, dense bool) ([]chartref.Query, []int) {
	u := float64(tick-1) / 360
	eye := contactPoint{.8 * math.Sin(2*math.Pi*u), 1.55, 2.7 + .8*math.Cos(2*math.Pi*u)}
	pitch, yaw := -8*math.Pi/180, 0.
	if u > .34 && u < .84 {
		yaw = 155 * math.Pi / 180 * (1 - math.Cos(4*math.Pi*(u-.34))) / 2
	}
	forward := contactPoint{-math.Sin(yaw), math.Sin(pitch) * math.Cos(yaw), -math.Cos(pitch) * math.Cos(yaw)}
	right := forward.Cross(contactPoint{0, 1, 0}).Normal()
	view := demandView{eye, right, forward.Cross(right), forward, 1280, 720, 360 / math.Tan(math.Pi/6), .05, 40}
	for i, f := range w.faces {
		if w.names[i] == "Vermilion" {
			for _, p := range f.P {
				d := visibleWorld(p).Subtract(eye)
				if view.focal*d.Dot(right)+640.5*d.Dot(forward) >= 0 {
					t.Fatal("Vermilion in view", tick)
				}
			}
		}
	}
	origin := matrix.NewVec3(eye[0], eye[1], eye[2])
	var pixels []chartref.Query
	var bins [256][]int
	for y := range view.height {
		for x := range view.width {
			ray := view.ray(x, y)
			p := eye.Add(ray.Scale((-2.325 - eye[2]) / ray[2]))
			if !(p[0] >= 1.4 && p[0] <= 1.9 && p[1] >= .98 && p[1] <= 1.54) {
				continue
			}
			point := matrix.NewVec3(p[0], p[1], -2.325)
			h, ok := w.tree.Intersect(tinybvh.Ray{Origin: origin, Direction: point.Subtract(origin), Limit: 2})
			if !ok || w.names[h.Prim] != "EastPier" || math.Abs(float64(h.T)-1) > 1e-5 || w.normals[h.Prim][2] < .999 {
				t.Fatal("unexpected primary visibility", tick, x, y)
			}
			shadow, ok := w.tree.Intersect(tinybvh.Ray{Origin: lamp.Position, Direction: point.Subtract(lamp.Position), Limit: 1})
			if !ok || w.names[shadow.Prim] != "Monolith" {
				t.Fatal("direct shadow changed", tick, x, y)
			}
			k := min(15, int((p[0]-1.4)*16/.5)) + 16*min(15, int((p[1]-.98)*16/.56))
			bins[k] = append(bins[k], len(pixels))
			pixels = append(pixels, chartref.Query{Face: int(h.Prim), Position: point})
		}
	}
	if len(pixels) != expected {
		t.Fatal("independent donor patch count", tick, len(pixels), expected)
	}
	if dense {
		return pixels, slices.Repeat([]int{1}, len(pixels))
	}
	rng := rand.New(rand.NewPCG(0x5bc150a, uint64(tick)))
	var chosen []chartref.Query
	var weights []int
	for _, bin := range bins {
		if len(bin) == 0 {
			t.Fatal("empty patch stratum", tick)
		}
		chosen = append(chosen, pixels[bin[rng.IntN(len(bin))]])
		weights = append(weights, len(bin))
	}
	return chosen, weights
}

// CPU replay of the fixed radial strata, tangent basis and digital shift
// in firsthit_packet.comp or firsthit.comp. The latter uses exported face
// order, which can differ from runtime draw order. CPU trigonometry and
// TinyBVH intersections do not establish bitwise device agreement.
func (w *reflectorWorld) estimate(t *testing.T, q chartref.Query, lamp incident.Source, packet bool) (matrix.Vec3, int, int) {
	n := w.normals[q.Face]
	p := q.Position.Add(w.lifts[q.Face])
	u := (matrix.Vec3{1, 0, 0}).Cross(n).Normal() // EastPier +Z
	v := n.Cross(u)
	shift := uint32(29)
	if !packet {
		shift += uint32(q.Face) * 0x9e3779b9
	}
	shift ^= shift >> 16
	shift *= 0x7feb352d
	shift ^= shift >> 15
	var samples [32]areaSample
	hits := 0
	for i := range samples {
		z := (matrix.Float(i) + .5) / 32
		angle := matrix.Float(bits.Reverse32(uint32(i))^shift) * 1.46291808e-9
		d := u.Scale(matrix.Cos(angle)).Add(v.Scale(matrix.Sin(angle))).Scale(matrix.Sqrt(z)).Add(n.Scale(matrix.Sqrt(1 - z)))
		s := sourceHit(w.areaWorld, p, d)
		if s.face >= 0 && w.names[s.face] == "Vermilion" {
			samples[i] = s // the black variant is zero on this entire object
			hits++
		}
	}
	work := w.relight(t, samples[:], lamp)
	var sum matrix.Vec3
	for _, s := range samples {
		sum = sum.Add(s.light)
	}
	return sum.Scale(1. / 32), hits, work.lit
}

type reflectorStats struct {
	pixels, queries, positive, lost int
	negative                        int
	minRed                          matrix.Float
	hits, lit                       int
	ref, got, variance              float64
	err                             visibleError
}

func (s *reflectorStats) add(ref chartref.Estimate, got, rho matrix.Vec3, weight, hits, lit int) {
	s.pixels += weight
	s.queries++
	if ref.RGB[0] > 0 {
		if s.positive == 0 || got[0] < s.minRed {
			s.minRed = got[0]
		}
		s.positive++
		if got[0] < 0 {
			s.negative++
		}
		if !(got[0] > 0) {
			s.lost++
		}
	}
	s.hits += hits
	s.lit += lit
	s.ref += float64(weight) * float64(ref.RGB[0])
	s.got += float64(weight) * float64(got[0])
	sigma := float64(weight) * float64(ref.StdErr[0])
	s.variance += sigma * sigma
	s.err.add(ref, chartref.Estimate{RGB: got}, rho, weight)
}

func (s *reflectorStats) report(t *testing.T, method, region string, id int) {
	if s.ref <= 0 || s.err.truth <= 0 {
		t.Fatal("missing reference signal", region, id)
	}
	n := float64(s.pixels)
	t.Logf("%s %s=%d pixels=%d queries=%d lost/positive=%d/%d donorHits/lit=%d/%d refR=%.8g refR_SE=%.3g gotR=%.8g redEnergy=%.3f%% receiverY_NMAE=%.3f%% meanRefY_SE/truth=%.3f%%",
		method, region, id, s.pixels, s.queries, s.lost, s.positive, s.hits, s.lit, s.ref/n, math.Sqrt(s.variance)/n, s.got/n,
		100*s.got/s.ref, 100*s.err.absolute/s.err.truth, 100*s.err.noise/s.err.truth)
}

// Direct queries only. No bin approximation, interpolation, material
// specular, display conversion or later bounce. Red is incident E/pi.
// Y errors include receiver diffuse reflectance. SE measures reference
// direction noise only, never sparse spatial selection or renderer bias.
func TestVisibleReflector(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("set KAIJU_GI_CHART_INPUT for public FP32 inputs")
	}
	dense := os.Getenv("KAIJU_GI_REFLECTOR_DENSE") == "1"
	w := newReflectorWorld(t, dir)
	const rays = 4096 // eight randomized replicates, under 64M worst-case rays per tick
	methods := [2]string{"packet32", "exportFace32"}
	var all [2]reflectorStats
	byFace := make([][2]reflectorStats, len(w.faces))
	t.Logf("Gallery hidden donor dense=%t reference=%d direct incident E/pi, unweighted sample counts, pixel-weighted errors", dense, rays)
	for _, sample := range [][2]int{{110, 4781}, {120, 5043}, {130, 5476}, {140, 7178}, {294, 4276}, {304, 3661}, {314, 3536}, {324, 3422}} {
		tick := sample[0]
		lamp, power := visibleLamp("gallery", tick)
		if power != 12 {
			t.Fatal("unexpected lamp", tick)
		}
		queries, weights := w.patch(t, tick, sample[1], lamp, dense)
		refs, err := chartref.Evaluate(w.faces, []incident.Source{lamp}, w.delta, queries, rays, 0xbd651a4+uint64(tick))
		if err != nil {
			t.Fatal(err)
		}
		var frame [2]reflectorStats
		for i, q := range queries {
			rho := visibleAlbedo(q, w.faces[q.Face], &w.donors[q.Face])
			for k := range methods {
				rgb, hits, lit := w.estimate(t, q, lamp, k == 0)
				for _, s := range []*reflectorStats{&frame[k], &all[k], &byFace[q.Face][k]} {
					s.add(refs[i], rgb, rho, weights[i], hits, lit)
				}
			}
		}
		for k, method := range methods {
			frame[k].report(t, method, "tick", tick)
		}
	}
	for k, method := range methods {
		for face := range byFace {
			if byFace[face][k].queries != 0 {
				byFace[face][k].report(t, method, "exportFace", face)
			}
		}
		if all[k].pixels != 37373 {
			t.Fatal("patch weights", all[k].pixels)
		}
		all[k].report(t, method, "poweredTicks", 8)
	}
}
