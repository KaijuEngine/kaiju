//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"bufio"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// Decode the saved variable-length intervals independently. The mass is
// stored as a 5-bit exponent and seven fraction bits, not as IEEE half.
func intervalReferenceDecode(w uint32) (int, int, float64) {
	start, length := int(w&16383), 1+int((w>>14)&63)
	exponent, fraction := int(w>>27), int(w>>20&127)
	if exponent == 0 {
		return start, start + length, math.Ldexp(float64(fraction), -37)
	}
	return start, start + length, math.Ldexp(float64(fraction+128), exponent-38)
}

// Rebuild the original model permutation from the first box corner of
// each group. Verify both the geometry hash and the whole serialized file.
func intervalReferenceRead(t *testing.T, dir, path string, world *reflectorWorld) (*PieceAtlas, []Placement, []int, []firsthit.Query, []uint32, []uint32) {
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	digest := sha256.New()
	r := bufio.NewReader(io.TeeReader(file, digest))
	read := func(dst any) {
		if err := binary.Read(r, binary.LittleEndian, dst); err != nil {
			t.Fatal(err)
		}
	}
	var key [32]byte
	read(&key)
	a, err := ReadPrepared(r, len(world.faces))
	if err != nil || len(a.Taps) != 35668 {
		t.Fatal("wrong Gallery", err, len(a.Taps))
	}
	parts := visibleParts(t, dir, "gallery")
	ordered := make([]Placement, len(parts))
	to := make([]int, len(world.faces))
	h := sha256.New()
	io.WriteString(h, "kaiju/exposed-32/1")
	for i := range ordered {
		for j, p := range parts {
			if len(p.Positions) == 0 {
				continue
			}
			c := p.Positions[0]
			for _, v := range p.Positions {
				c[0], c[1], c[2] = min(c[0], v[0]), min(c[1], v[1]), max(c[2], v[2])
			}
			if c != a.Axes[12*i].Origin {
				continue
			}
			ordered[i], parts[j] = p, Placement{}
			for k := range 12 {
				to[12*j+k] = 12*i + k
			}
			binary.Write(h, binary.LittleEndian, [2]uint64{uint64(len(p.Positions)), uint64(len(p.Indices))})
			binary.Write(h, binary.LittleEndian, p.Positions)
			binary.Write(h, binary.LittleEndian, p.Indices)
			break
		}
		if len(ordered[i].Positions) == 0 {
			t.Fatal("missing box", i)
		}
	}
	if sha256.Sum256(append(h.Sum(nil), "intervals/1"...)) != key {
		t.Fatal("wrong interval key")
	}
	var n uint32
	read(&n)
	if n == 0 || n > 16384 {
		t.Fatal("bad basis length", n)
	}
	basis := make([]firsthit.Query, n)
	read(basis)
	offsets := make([]uint32, len(a.Taps)+1)
	read(offsets)
	if offsets[0] != 0 || offsets[len(a.Taps)] > MaxIntervalWords {
		t.Fatal("invalid offsets")
	}
	words := make([]uint32, offsets[len(a.Taps)])
	read(words)
	if _, err := r.ReadByte(); err != io.EOF {
		t.Fatal("trailing bytes")
	}
	hash := fmt.Sprintf("%x", digest.Sum(nil))
	if hash != "08e9cdfaacc56fb79b9db0c4dd8d051a64acee1b03670648db3a31034c1ea155" {
		t.Fatal("wrong saved interval file", hash)
	}
	var peak, empty, members int
	var gain float64
	for i := range a.Taps {
		n := offsets[i+1] - offsets[i]
		if n > 512 || offsets[i+1] > uint32(len(words)) {
			t.Fatal("bad row length", i, n)
		}
		peak = max(peak, int(n))
		if n == 0 {
			empty++
		}
		var total float64
		end := 0
		for _, w := range words[offsets[i]:offsets[i+1]] {
			b, z, m := intervalReferenceDecode(w)
			if b < end || z > len(basis) || !(m > 0) {
				t.Fatal("overlap or invalid interval", i, w)
			}
			for _, q := range basis[b:z] {
				if q.Face != basis[b].Face {
					t.Fatal("mixed faces", i, w)
				}
			}
			total += m
			members += z - b
			end = z
		}
		if total > 1 {
			t.Fatal("gain", i, total)
		}
		gain = max(gain, total)
	}
	t.Logf("sha256=%s donors=%d rows=%d intervals=%d members=%d maxRow=%d empty=%d peakGain=%.9f", hash, len(basis), len(a.Taps), len(words), members, peak, empty, gain)
	return &a, ordered, to, basis, offsets, words
}

// For the regularly sampled rows reproduce all four strata, shadow rays
// and projected masses before quantization. This also bounds the amount
// of transport reassigned to lit/unlit donors within a single visible run.
func intervalReferenceRows(t *testing.T, parts []Placement, e *panelExchange, a *PieceAtlas, offsets, words []uint32, signals []matrix.Vec3) {
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	geo, err := contactGeometry(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	generated, _, err := visitPieceDonors(parts, l, 16384, true, func(p exteriorPolygon) { e.poly = append(e.poly, slices.Clone(p)) })
	if err != nil || !slices.Equal(generated, e.basis) {
		t.Fatal("donor identity", err)
	}
	var vertices []matrix.Vec3
	for _, f := range e.faces {
		vertices = append(vertices, f.P[:]...)
	}
	writer, err := tinybvh.New(vertices, nil, tinybvh.Options{Layout: tinybvh.Wide8, Workers: 2})
	if err != nil {
		t.Fatal(err)
	}
	weights, temp := make([]float64, len(generated)), make([]float64, len(generated))
	var n, members, mixed, miss, ties int
	var mass, flat, lit, gain, loss, round float64
	for i := 0; i < len(a.Taps); i += 251 {
		clear(weights)
		qs, _ := maskFootprint(t, a, geo, e, i)
		for _, q := range qs {
			p, normal, lift := e.data(q)
			o := p.Add(lift)
			clear(temp)
			var total float64
			for j, b := range e.basis {
				u, v, _ := e.data(b)
				d := u.Subtract(o)
				if b.Face == q.Face || normal.Dot(d) <= 0 || v.Dot(d) >= 0 {
					continue
				}
				r := tinybvh.Ray{Origin: o, Direction: d, Limit: 1.0001}
				h, ok := writer.Intersect(r)
				if !ok || h.Prim != b.Face {
					continue
				}
				k, ok := e.tree.Intersect(r)
				if !ok || k.Prim != b.Face {
					if !ok || math.Abs(float64(k.T)-1) > 1e-5 {
						t.Fatal("independent occlusion", i, j, k)
					}
					for _, p := range e.faces[k.Prim].P {
						if p.Subtract(e.faces[b.Face].P[0]).Dot(v) != 0 {
							t.Fatal("not coplanar", i, j)
						}
					}
					ties++
				}
				temp[j] = panelFactor(e.poly[j], cacheWorld(o), cacheWorld(normal))
				total += temp[j]
			}
			scale := .25 / max(1, total)
			for j, w := range temp {
				weights[j] += w * scale
			}
		}
		for _, w := range words[offsets[i]:offsets[i+1]] {
			b, z, m := intervalReferenceDecode(w)
			var sum, on float64
			active := 0
			for j := b; j < z; j++ {
				if weights[j] <= 0 {
					t.Fatal("unsupported interval member", i, j)
				}
				sum += weights[j]
				if signals[j] != (matrix.Vec3{}) {
					on += weights[j]
					active++
				}
				weights[j] = 0
			}
			if !(m <= sum+1e-15 && sum-m < max(0x1p-37, sum/128)+1e-15) {
				t.Fatal("mass reassigned outside interval", i, w, m, sum)
			}
			est := sum * float64(active) / float64(z-b)
			mass += sum
			round += sum - m
			lit += on
			flat += est
			gain += max(0, est-on)
			loss += max(0, on-est)
			if active > 0 && active < z-b {
				mixed++
			}
			n++
			members += z - b
		}
		for _, w := range weights {
			if w >= 0x1p-37 {
				miss++
			}
		}
	}
	t.Logf("tick=12 independently checked every 251st row intervals=%d members=%d ties=%d missing=%d mixed=%d totalMass=%.7g litMass=%.7g averagedLitMass=%.7g movedToLit=%.7g movedToDark=%.7g quantLoss=%.7g", n, members, ties, miss, mixed, mass, lit, flat, gain, loss, round)
	if miss != 0 {
		t.Error("missing positive members")
	}
}

// Cross-check real lamp segments with the default TinyBVH layout, then
// sum members directly (without prefix differences) on a row sample.
func intervalReferenceUpdate(t *testing.T, e *panelExchange, field *firsthit.Transfer, m []firsthit.MaterialFace, offsets, words []uint32, lights []incident.Source, tick int) []matrix.Vec3 {
	values, changed, err := field.Update(lights)
	if err != nil || !changed || len(values) != len(offsets)-1 {
		t.Fatal("update", tick, err)
	}
	signals := field.AttributionSignals()
	var lit, blocked, diff int
	for i, q := range e.basis {
		rho, emission := m[q.Face].Sample(q.U, q.V)
		if emission != (matrix.Vec3{}) {
			t.Fatal("unexpected Gallery emission")
		}
		want := false
		if len(lights) > 0 && lights[0].Radiance != (matrix.Vec3{}) && rho != (matrix.Vec3{}) {
			o, n, lift := e.data(q)
			d := lights[0].Position.Subtract(o)
			if d.Dot(n) > 0 && (lights[0].ClusterRange <= 0 || d.Length() < lights[0].ClusterRange) {
				origin := o.Add(lift)
				want = !e.tree.IsOccluded(tinybvh.Ray{Origin: origin, Direction: lights[0].Position.Subtract(origin), Limit: 1})
				if !want {
					blocked++
				}
			}
		}
		if want {
			lit++
		}
		if want != (signals[i] != (matrix.Vec3{})) {
			diff++
		}
	}
	var maxDelta float64
	for i := 0; i < len(values); i += 37 {
		var sum [3]float64
		for _, w := range words[offsets[i]:offsets[i+1]] {
			lo, hi, mass := intervalReferenceDecode(w)
			for _, v := range signals[lo:hi] {
				for k, c := range v {
					sum[k] += float64(c) * mass / float64(hi-lo)
				}
			}
		}
		for k, c := range values[i] {
			d := math.Abs(float64(c) - sum[k])
			if !(d <= 2e-7*max(1, sum[k])) || (sum[k] == 0) != (c == 0) {
				t.Fatal("member sum mismatch", i, k, c, sum[k])
			}
			maxDelta = max(maxDelta, d)
		}
	}
	t.Logf("tick=%d lit=%d blocked=%d lampDiff=%d sampledGatherMaxAbs=%.3g", tick, lit, blocked, diff, maxDelta)
	if diff != 0 {
		t.Error("lamp visibility disagreement", tick, diff)
	}
	return values
}

// Replay the Gallery binary only. The common reference and CPU publication
// helpers are shared with the packet comparison. This never dispatches GPU work.
func TestIntervalGalleryReference(t *testing.T) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_INTERVAL_INPUT")
	if dir == "" || path == "" || matrix.FloatBits != 32 {
		t.Skip("requires Gallery interval geometry and public FP32 charts")
	}
	world := newReflectorWorld(t, dir)
	a, parts, to, basis, offsets, words := intervalReferenceRead(t, dir, path, world)
	e := panelExchange{faces: slices.Clone(world.faces), basis: basis}
	donors, black := slices.Clone(world.donors), slices.Clone(world.black)
	for src, dst := range to {
		e.faces[dst], donors[dst], black[dst] = world.faces[src], world.donors[src], world.black[src]
	}
	var vertices []matrix.Vec3
	for _, f := range e.faces {
		vertices = append(vertices, f.P[:]...)
	}
	var err error
	e.tree, err = tinybvh.New(vertices, nil, tinybvh.Options{Workers: 2})
	if err != nil {
		t.Fatal(err)
	}
	makeField := func(m []firsthit.MaterialFace) *firsthit.Transfer {
		// Match the exact-length slices allocated by the prepared file reader.
		index, runs := make([]uint32, len(offsets)), make([]uint32, len(words))
		copy(index, offsets)
		copy(runs, words)
		f, err := firsthit.NewIntervalRanges(e.faces, m, a.Queries, basis, index, runs)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	m, bm := firstMaterials(donors), firstMaterials(black)
	field, control := makeField(m), makeField(bm)
	t.Logf("CPU field bytes=%d", field.Bytes())
	publish := func(v []matrix.Vec3) []uint32 {
		buf := make([]byte, 8*a.Width*a.Height)
		if !attributionPack(buf, a.Taps, v) {
			t.Fatal("invalid publication")
		}
		data := make([]uint32, len(buf)/4)
		for i := range data {
			data[i] = binary.LittleEndian.Uint32(buf[4*i:])
		}
		return data
	}
	screen := func(label string, tick int, s reflectorStats) {
		s.report(t, label, "tick", tick)
		t.Logf("%s tick=%d receiverY=%.4f%% refNoise=%.4f%% negative=%d", label, tick, 100*s.err.estimate/s.err.truth, 100*s.err.noise/s.err.truth, s.negative)
		if s.positive == 0 || s.lost != 0 || !(s.err.absolute <= .15*s.err.truth &&
			s.err.estimate >= .95*s.err.truth && s.err.estimate <= 1.05*s.err.truth &&
			s.got >= .95*s.ref && s.got <= 1.05*s.ref) {
			t.Errorf("%s tick %d outside interval reference limits", label, tick)
		}
	}
	var hidden reflectorStats
	var first []uint32
	for _, pair := range [][2]int{{12, 0}, {110, 4781}, {120, 5043}, {130, 5476}, {140, 7178}, {294, 4276}, {304, 3661}, {314, 3536}, {324, 3422}, {325, 0}, {361, 0}, {0, 0}, {12, 0}} {
		tick, count := pair[0], pair[1]
		lamp, power := visibleLamp("gallery", max(tick, 1))
		lights := []incident.Source{lamp}
		if tick == 0 {
			lights = nil
			power = 0
		}
		v := intervalReferenceUpdate(t, &e, field, m, offsets, words, lights, tick)
		pixels := publish(v)
		if slices.ContainsFunc(pixels, func(x uint32) bool { return x != 0 }) != (power != 0) {
			t.Fatal("blackout", tick)
		}
		if tick == 12 && first != nil {
			if !slices.Equal(pixels, first) {
				t.Fatal("different return image")
			}
			continue
		}
		var q []chartref.Query
		var weights []int
		var dark []uint32
		rho := world.delta
		rays, seed := 4096, 0xbd651a4+uint64(tick)
		if tick == 12 {
			first = pixels
			intervalReferenceRows(t, parts, &e, a, offsets, words, field.AttributionSignals())
			raw := visibleParts(t, dir, "gallery")
			l, err := BuildCompact(raw, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			r := newVisibleRaster(t, raw, l)
			s := newVisibleSupport(t, raw, l)
			s.detail = newVisibleDetail(t, raw, l)
			r.project(t, visibleTourView("gallery", 12))
			pairs, w, _ := r.samples(t, s)
			weights = w
			for i := range w {
				q = append(q, pairs[2*i])
			}
			rho = world.rho
			rays, seed = 16384, 0xc5be3741
		} else if count > 0 {
			if slices.Equal(pixels, first) {
				t.Fatal("stale lamp", tick)
			}
			dark = publish(intervalReferenceUpdate(t, &e, control, bm, offsets, words, lights, tick))
			q, weights = world.patch(t, tick, count, lamp, false)
		} else {
			continue
		}
		ref, err := chartref.Evaluate(world.faces, lights, rho, q, rays, seed)
		if err != nil {
			t.Fatal(err)
		}
		var s reflectorStats
		for i, p := range q {
			r := visibleAlbedo(p, world.faces[p.Face], &world.donors[p.Face])
			p.Face = to[p.Face]
			var sample matrix.Vec3
			pieceTransferTaps(a, p, func(at int, w matrix.Float) {
				rgb := packetPublished(pixels, at)
				if dark != nil {
					rgb = rgb.Subtract(packetPublished(dark, at))
				}
				sample.AddAssign(rgb.Scale(w))
			})
			s.add(ref[i], sample, r, weights[i], 0, 0)
			if dark != nil {
				hidden.add(ref[i], sample, r, weights[i], 0, 0)
			}
		}
		screen("interval16F", tick, s)
	}
	screen("hidden16F", 8, hidden)
}
