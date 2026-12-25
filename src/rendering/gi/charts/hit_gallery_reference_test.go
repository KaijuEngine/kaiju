//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/bits"
	"math/rand/v2"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// Use only the geometry and per-row addresses in the known ring player.
// Do not read the interval basis or any lighting from the reference file.
func hitGalleryGeometry(t *testing.T, dir, path, placements string) (PieceAtlas, []int, []int) {
	raw, err := os.ReadFile(placements)
	if err != nil {
		t.Fatal(err)
	}
	var parts []Placement
	if err = json.Unmarshal(raw, &parts); err != nil {
		t.Fatal(err)
	}
	source := visibleParts(t, dir, "gallery")
	if len(parts) != 23 || len(parts) != len(source) {
		t.Fatal("wrong Gallery placements")
	}
	h := sha256.New()
	io.WriteString(h, "kaiju/exposed-32/1")
	var from []int
	to := make([]int, 276)
	for i, p := range parts {
		j := slices.IndexFunc(source, func(q Placement) bool {
			return slices.Equal(p.Positions, q.Positions) && slices.Equal(p.Indices, q.Indices)
		})
		if j < 0 || len(p.Indices) != 36 {
			t.Fatal("unmatched Gallery box", i)
		}
		source[j] = Placement{}
		for k := range 12 {
			from = append(from, 12*j+k)
			to[12*j+k] = 12*i + k
		}
		binary.Write(h, binary.LittleEndian, [2]uint64{uint64(len(p.Positions)), uint64(len(p.Indices))})
		binary.Write(h, binary.LittleEndian, p.Positions)
		binary.Write(h, binary.LittleEndian, p.Indices)
	}
	band := sha256.Sum256(append(h.Sum(nil), "band-flux/1"...))
	key := sha256.Sum256(append(band[:], "planar/3"...))
	raw, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != "e8b43bc37e23dd7bc84323e038891e25bb8cbada83c6467a4c04e4bc2518b037" || !bytes.Equal(raw[:32], key[:]) {
		t.Fatalf("bad ring geometry hash %x or placement key %x", sha256.Sum256(raw), key)
	}
	stream := bytes.NewReader(raw[32:])
	a, err := ReadBandPrepared(stream, len(from))
	if err != nil {
		t.Fatal(err)
	}
	a.MatchRing()
	if err = a.PrepareFans(parts, Layout{}, stream, nil); err != nil || len(a.Taps) != 35232 || len(a.Queries) != len(a.Taps) {
		t.Fatal("wrong ring reconstruction", len(a.Taps), err)
	}
	t.Logf("sha256=%x rows=%d fans=%d band=%d", sha256.Sum256(raw), len(a.Taps), a.nFan, len(a.bands))
	return a, from, to
}

type galleryHit struct {
	position, rho matrix.Vec3
	face          int
}

// Independently generate the specified Hammersley rays in the world
// tangent frame. Retain two-sided termination and arithmetic weight 1/32
// for every trial including misses and nonreflective hits.
func hitGalleryBuild(t *testing.T, w *reflectorWorld, a *PieceAtlas, from []int) ([][32]galleryHit, []chartref.Query) {
	hits := make([][32]galleryHit, len(a.Queries))
	queries := make([]chartref.Query, len(hits))
	var miss, back, black, front int
	for row, q := range a.Queries {
		face := from[q.Face]
		f := w.faces[face].P
		p := f[0].Add(f[1].Subtract(f[0]).Scale(q.U)).Add(f[2].Subtract(f[0]).Scale(q.V))
		queries[row] = chartref.Query{Position: p, Face: face}
		n, o := w.normals[face], p.Add(w.lifts[face])
		axis := matrix.Vec3{1, 0, 0}
		if matrix.Abs(n[0]) > .8 {
			axis = matrix.Vec3Up()
		}
		u := axis.Cross(n).Normal()
		v := n.Cross(u)
		for k := range 32 {
			r2 := (float64(k) + .5) / 32
			az := float64((bits.Reverse32(uint32(k))^uint32(row)*0x9e3779b9)>>8) * 0x1p-24
			s, c := math.Sincos(2 * math.Pi * az)
			d := u.Scale(matrix.Float(math.Sqrt(r2) * c)).Add(v.Scale(matrix.Float(math.Sqrt(r2) * s))).Add(n.Scale(matrix.Float(math.Sqrt(1 - r2))))
			h, ok := w.tree.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: matrix.FloatMax})
			if !ok {
				miss++
				continue
			}
			if w.normals[h.Prim].Dot(d) >= 0 {
				back++
				continue
			}
			rho := w.rho(int(h.Prim), h.U, h.V)
			if rho == (matrix.Vec3{}) {
				black++
				continue
			}
			g := w.faces[h.Prim].P
			at := g[0].Add(g[1].Subtract(g[0]).Scale(h.U)).Add(g[2].Subtract(g[0]).Scale(h.V))
			hits[row][k] = galleryHit{at, rho, int(h.Prim)}
			front++
		}
	}
	t.Logf("rays=%d frontReflective=%d miss=%d back=%d black=%d", len(hits)*32, front, miss, back, black)
	return hits, queries
}

func hitGalleryLight(t *testing.T, w *reflectorWorld, hits [][32]galleryHit, light incident.Source, tick int) ([]matrix.Vec3, []matrix.Vec3) {
	full, control := make([]matrix.Vec3, len(hits)), make([]matrix.Vec3, len(hits))
	if light.Radiance == (matrix.Vec3{}) {
		return full, control
	}
	tested, lit, positive, verm := 0, 0, 0, 0
	for row, cache := range hits {
		for _, h := range cache {
			if h.rho == (matrix.Vec3{}) {
				continue
			}
			d := light.Position.Subtract(h.position)
			dist := d.Length()
			if dist == 0 {
				continue
			}
			cos := min(1, w.normals[h.face].Dot(d.Shrink(dist)))
			if cos <= 0 {
				continue
			}
			tested++
			o := h.position.Add(w.lifts[h.face])
			if w.tree.IsOccluded(tinybvh.Ray{Origin: o, Direction: light.Position.Subtract(o), Limit: 1}) {
				continue
			}
			lit++
			atten := 1 / max(.0001, light.Constant+light.Linear*dist+light.Quadratic*dist*dist)
			signal := light.Radiance.Scale(cos * atten).Multiply(h.rho).Scale(1 / math.Pi)
			full[row].AddAssign(signal)
			if w.names[h.face] != "Vermilion" {
				control[row].AddAssign(signal)
			} else {
				verm++
			}
		}
		full[row] = full[row].Scale(1. / 32)
		control[row] = control[row].Scale(1. / 32)
		if full[row] != (matrix.Vec3{}) {
			positive++
		}
	}
	t.Logf("tick=%d shadowSegments=%d lit=%d litVermilion=%d litRows=%d", tick, tested, lit, verm, positive)
	return full, control
}

func hitGalleryPack(t *testing.T, a *PieceAtlas, rgb []matrix.Vec3) []uint32 {
	buf := make([]byte, 8*a.Width*a.Height)
	if !attributionPack(buf, a.Taps, rgb) {
		t.Fatal("invalid half publication")
	}
	out := make([]uint32, len(buf)/4)
	for i := range out {
		out[i] = binary.LittleEndian.Uint32(buf[4*i:])
	}
	return out
}

func hitGalleryScore(t *testing.T, name string, id int, s reflectorStats) {
	s.report(t, name, "tick", id)
	pass := s.positive > 0 && s.lost == 0 && s.err.absolute <= .15*s.err.truth && s.err.estimate >= .95*s.err.truth && s.err.estimate <= 1.05*s.err.truth && s.got >= .95*s.ref && s.got <= 1.05*s.ref
	t.Logf("%s tick=%d Y=%.4f%% negative=%d intervalLimitsMet=%t", name, id, 100*s.err.estimate/s.err.truth, s.negative, pass)
}

// Independent uniform random cosine rays for the donor-only patch. Hold
// the actual receiver addresses fixed, including their spatial weights.
// A count-only estimate grants the exact conditional mean per successful
// ray. Disagreement there cannot come from texture or attenuation variation.
func hitGalleryWindow(t *testing.T, w *reflectorWorld, a *PieceAtlas, to []int, sites []chartref.Query, hits [][32]galleryHit, probes []chartref.Query, weights []int, lamp incident.Source, tick int, ref []chartref.Estimate, values, control []matrix.Vec3) {
	row := make([]int, a.Width*a.Height)
	for i, x := range a.Taps {
		row[x] = i + 1
	}
	usage := make([]float64, len(sites))
	var ideal, raw, support, truth float64
	for i, q := range probes {
		truth += float64(weights[i]) * float64(ref[i].RGB[0])
		q.Face = to[q.Face]
		pieceTransferTaps(a, q, func(at int, f matrix.Float) {
			if f <= 0 {
				return
			}
			if row[at] == 0 {
				t.Fatal("unmapped hidden tap", at)
			}
			usage[row[at]-1] += float64(weights[i]) * float64(f)
		})
	}
	const draws = 65536
	used, covered := 0, 0
	var mass, coveredMass, expected float64
	lo, hi := matrix.FloatMax, matrix.Float(0)
	for i, weight := range usage {
		if weight == 0 {
			continue
		}
		used++
		mass += weight
		q := sites[i]
		rng := rand.New(rand.NewPCG(0x31f03, uint64(i)))
		n := w.normals[q.Face]
		axis := matrix.Vec3{1, 0, 0}
		if matrix.Abs(n[0]) > .8 {
			axis = matrix.Vec3Up()
		}
		u := axis.Cross(n).Normal()
		v := n.Cross(u)
		first, lit, sparse := 0, 0, 0
		var sum float64
		contribution := func(p matrix.Vec3, id int, rho matrix.Float) matrix.Float {
			d := lamp.Position.Subtract(p)
			o := p.Add(w.lifts[id])
			if d.Dot(w.normals[id]) <= 0 || w.tree.IsOccluded(tinybvh.Ray{Origin: o, Direction: lamp.Position.Subtract(o), Limit: 1}) {
				return 0
			}
			dist := d.Length()
			return lamp.Radiance[0] * rho * d.Dot(w.normals[id]) / (math.Pi * dist * (lamp.Constant + lamp.Linear*dist + lamp.Quadratic*dist*dist))
		}
		for range draws {
			r2 := rng.Float64()
			s, c := math.Sincos(2 * math.Pi * rng.Float64())
			d := u.Scale(matrix.Float(math.Sqrt(r2) * c)).Add(v.Scale(matrix.Float(math.Sqrt(r2) * s))).Add(n.Scale(matrix.Float(math.Sqrt(1 - r2))))
			h, ok := w.tree.Intersect(tinybvh.Ray{Origin: q.Position.Add(w.lifts[q.Face]), Direction: d, Limit: matrix.FloatMax})
			if !ok || w.names[h.Prim] != "Vermilion" || w.normals[h.Prim].Dot(d) >= 0 {
				continue
			}
			first++
			f := w.faces[h.Prim].P
			p := f[0].Add(f[1].Subtract(f[0]).Scale(h.U)).Add(f[2].Subtract(f[0]).Scale(h.V))
			rho := w.rho(int(h.Prim), h.U, h.V)[0]
			lo, hi = min(lo, rho), max(hi, rho)
			if r := contribution(p, int(h.Prim), rho); r > 0 {
				lit++
				sum += float64(r)
			}
		}
		for _, h := range hits[i] {
			if w.names[h.face] == "Vermilion" && contribution(h.position, h.face, h.rho[0]) > 0 {
				sparse++
			}
		}
		if sparse > 0 {
			covered++
			coveredMass += weight
		}
		ideal += weight * sum / draws
		raw += weight * float64(values[i][0]-control[i][0])
		if lit > 0 {
			support += weight * (sum / float64(lit)) * float64(sparse) / 32
		}
		expected += weight * float64(lit) * 32 / draws
		t.Logf("window tick=%d row=%d weight=%.4f receiver=%d p=(%v) first/lit/65536=%d/%d meanHits32=%.4f actualLit32=%d rawR=%.6f denseR=%.6f", tick, i, weight, q.Face, q.Position, first, lit, float64(lit)*32/draws, sparse, values[i][0]-control[i][0], sum/draws)
	}
	t.Logf("window tick=%d covered=%d/%d weightedSupport=%.3f%% meanExpectedHits32=%.4f donorRhoRange=[%.7g %.7g] energyVsPublic[idealTap countOnly raw32]=[%.3f %.3f %.3f]%%", tick, covered, used, 100*coveredMass/mass, expected/mass, lo, hi, 100*ideal/truth, 100*support/truth, 100*raw/truth)
}

// Preserve the occupied positions, weights, seeds and eight independent
// hidden-donor screens from TestIntervalGalleryReference. The raw-site
// control omits interpolation and half storage to isolate angular noise.
func TestHitGalleryReference(t *testing.T) {
	dir, path, placements := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_INTERVAL_INPUT"), os.Getenv("KAIJU_GI_GALLERY_PLACEMENTS")
	if dir == "" || path == "" || placements == "" || matrix.FloatBits != 32 {
		t.Skip("requires Gallery ring and public charts")
	}
	w := newReflectorWorld(t, dir)
	a, from, to := hitGalleryGeometry(t, dir, path, placements)
	hits, sites := hitGalleryBuild(t, w, &a, from)
	var first []uint32
	var hidden reflectorStats
	for _, pair := range [][2]int{{12, 0}, {110, 4781}, {120, 5043}, {130, 5476}, {140, 7178}, {294, 4276}, {304, 3661}, {314, 3536}, {324, 3422}, {325, 0}, {361, 0}, {0, 0}, {12, 0}} {
		tick, count := pair[0], pair[1]
		lamp, _ := visibleLamp("gallery", max(tick, 1))
		if tick == 0 {
			lamp = incident.Source{}
		}
		values, control := hitGalleryLight(t, w, hits, lamp, tick)
		pixels := hitGalleryPack(t, &a, values)
		if slices.ContainsFunc(pixels, func(v uint32) bool { return v != 0 }) != (lamp.Radiance != (matrix.Vec3{})) {
			t.Fatal("blackout", tick)
		}
		if tick == 12 && first != nil {
			if !slices.Equal(first, pixels) {
				t.Fatal("return differs")
			}
			continue
		}
		lights := []incident.Source{lamp}
		var probes []chartref.Query
		var weights []int
		var dark []uint32
		rho := w.delta
		rays, seed := 4096, 0xbd651a4+uint64(tick)
		if tick == 12 {
			first = pixels
			for i := 0; i < len(sites); i += 251 {
				probes = append(probes, sites[i])
			}
			exact, err := chartref.Evaluate(w.faces, lights, w.rho, probes, 16384, 0xc5be3741)
			if err != nil {
				t.Fatal(err)
			}
			var raw reflectorStats
			for i, q := range probes {
				raw.add(exact[i], values[i*251], visibleAlbedo(q, w.faces[q.Face], &w.donors[q.Face]), 1, 0, 0)
			}
			hitGalleryScore(t, "angularOnly", tick, raw)
			probes = nil
			parts := visibleParts(t, dir, "gallery")
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			r := newVisibleRaster(t, parts, l)
			s := newVisibleSupport(t, parts, l)
			s.detail = newVisibleDetail(t, parts, l)
			r.project(t, visibleTourView("gallery", tick))
			pairs, weight, _ := r.samples(t, s)
			weights = weight
			for i := range weights {
				probes = append(probes, pairs[2*i])
			}
			rho = w.rho
			rays, seed = 16384, 0xc5be3741
		} else if count > 0 {
			if slices.Equal(first, pixels) {
				t.Fatal("stale lamp", tick)
			}
			dark = hitGalleryPack(t, &a, control)
			probes, weights = w.patch(t, tick, count, lamp, false)
		} else {
			continue
		}
		ref, err := chartref.Evaluate(w.faces, lights, rho, probes, rays, seed)
		if err != nil {
			t.Fatal(err)
		}
		if tick == 110 || tick == 314 {
			hitGalleryWindow(t, w, &a, to, sites, hits, probes, weights, lamp, tick, ref, values, control)
		}
		var stats reflectorStats
		missing, litTaps := 0, 0
		for i, q := range probes {
			albedo := visibleAlbedo(q, w.faces[q.Face], &w.donors[q.Face])
			q.Face = to[q.Face]
			var sum matrix.Vec3
			var weight matrix.Float
			pieceTransferTaps(&a, q, func(at int, w matrix.Float) {
				if w <= 0 {
					return
				}
				weight += w
				rgb := packetPublished(pixels, at)
				if dark != nil {
					rgb = rgb.Subtract(packetPublished(dark, at))
				}
				if rgb[0] > 0 {
					litTaps++
				}
				sum.AddAssign(rgb.Scale(w))
			})
			if weight == 0 {
				missing++
			}
			stats.add(ref[i], sum, albedo, weights[i], 0, 0)
			if dark != nil {
				hidden.add(ref[i], sum, albedo, weights[i], 0, 0)
			}
		}
		t.Logf("tick=%d missingAddresses=%d positiveTapVisits=%d", tick, missing, litTaps)
		hitGalleryScore(t, "hit32Ring16F", tick, stats)
	}
	hitGalleryScore(t, "hiddenHit32Ring16F", 8, hidden)
}
