//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"bufio"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/bits"
	"os"
	"slices"
	"sync"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/rendering/textures"
	"kaijuengine.com/tinybvh"
)

// Do not rely on either fixture's ordering. The renderer groups placements by
// material while chartcheck preserves the scene export's original order.
type compactFixture struct {
	parts             []Placement
	key               [32]byte
	srcFaces          []incident.Triangle
	srcDonors, donors []visibleDonor
	toPlayer          []int
	layout            Layout
	atlas             PieceAtlas
	exchange          *panelExchange
	views             []compactView
}
type compactView struct {
	tick    int
	probes  []chartref.Query
	weights []int
}

func newCompactFixture(t *testing.T, dir, path string) *compactFixture {
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	c := &compactFixture{}
	if err := json.Unmarshal(b, &c.parts); err != nil {
		t.Fatal(err)
	}
	original := visibleParts(t, dir, "nocturne")
	c.srcFaces, c.srcDonors = visibleDonors(t, dir, "nocturne", original)
	if len(original) != 14 || len(c.parts) != 14 || len(c.srcFaces) != 36308 {
		t.Fatal("wrong Nocturne scene")
	}
	var starts, order []int
	offset := 0
	for _, p := range original {
		starts = append(starts, offset)
		offset += len(p.Indices) / 3
	}
	c.toPlayer = make([]int, offset)
	var faces []incident.Triangle
	h := sha256.New()
	io.WriteString(h, "kaiju/exposed-32/1")
	for i, p := range c.parts {
		j := slices.IndexFunc(original, func(q Placement) bool {
			return slices.Equal(p.Positions, q.Positions) && slices.Equal(p.Indices, q.Indices)
		})
		if j < 0 || slices.Contains(order, j) {
			t.Fatal("placement differs from public geometry", i, j)
		}
		order = append(order, j)
		for k := range len(p.Indices) / 3 {
			src := starts[j] + k
			c.toPlayer[src] = len(faces)
			faces = append(faces, c.srcFaces[src])
			c.donors = append(c.donors, c.srcDonors[src])
		}
		binary.Write(h, binary.LittleEndian, [2]uint64{uint64(len(p.Positions)), uint64(len(p.Indices))})
		binary.Write(h, binary.LittleEndian, p.Positions)
		binary.Write(h, binary.LittleEndian, p.Indices)
	}
	c.key = sha256.Sum256(append(h.Sum(nil), "compressed/1"...))
	t.Logf("player→chartcheck=%v faces=%d geometry=%x key=%x", order, len(faces), h.Sum(nil), c.key)
	c.layout, err = BuildCompact(c.parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	c.atlas, err = BuildExposedPieceAtlas(c.parts, c.layout)
	if err != nil || len(c.atlas.Taps) != 231875 {
		t.Fatal("wrong private atlas", len(c.atlas.Taps), err)
	}
	c.exchange = newPanelExchange(t, c.parts, c.layout, faces, c.donors)
	l, err := BuildCompact(original, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	r := newVisibleRaster(t, original, l)
	base, detail := newVisibleSupport(t, original, l), newVisibleDetail(t, original, l)
	for _, tick := range visibleTourSparse {
		r.project(t, visibleTourView("nocturne", tick))
		s, d := *base, *detail
		s.detail = &d
		pairs, weights, _ := r.samples(t, &s)
		v := compactView{tick: tick, weights: weights}
		pixels := 0
		for i, w := range weights {
			v.probes = append(v.probes, pairs[2*i])
			pixels += w
		}
		if pixels == 0 || pixels != r.measure(tick).hits || tick == 12 && (pixels != 741804 || len(weights) != 40) {
			t.Fatal("reference probes changed", tick, pixels, len(weights))
		}
		c.views = append(c.views, v)
	}
	return c
}

// Reconstruct a raw 128-slot row with the independent panel reference.
// Object budgets are assigned by marginal reduction in squared error.
// The dyadic mass is already quantized by the public reference. Read
// its exponent and mantissa from binary64, without using packetBits.
func compactReferenceRow(p *panelPackets, weights []float64) (row [128]uint32) {
	var groups []packetBudget
	for i, a := range p.offsets[:len(p.offsets)-1] {
		g := packetBudget{k: 1}
		for j := a; j < p.offsets[i+1]; j = (j | 7) + 1 {
			c := p.choose(j, min((j|7)+1, p.offsets[i+1]), weights)
			if c.mask != 0 {
				g.group = append(g.group, c)
				g.mass += c.mass
			}
		}
		if g.mass > 0 {
			groups = append(groups, g)
		}
	}
	for used := len(groups); used < len(row); used++ {
		winner, best := -1, 0.
		for i, g := range groups {
			if g.k == len(g.group) {
				continue
			}
			d := g.mass / float64(g.k*(g.k+1))
			if d > best {
				winner, best = i, d
			}
		}
		if winner < 0 {
			break
		}
		groups[winner].k++
	}
	at := 0
	emit := func(c packetChoice, w float64) {
		x := packetMass(w)
		if x == 0 {
			return
		}
		var code uint32
		if x < 0x1p-30 {
			code = uint32(x * 0x1p36)
		} else {
			code = uint32(math.Float64bits(x)>>46) - ((1023 - 31) << 6)
		}
		row[at] = uint32(c.id) | uint32(c.mask)<<13 | code<<21
		at++
	}
	for _, g := range groups {
		if g.k == len(g.group) {
			for _, c := range g.group {
				emit(c, c.mass)
			}
			continue
		}
		step := g.mass / float64(g.k)
		slot := 0
		var end float64
		for i, c := range g.group {
			end += c.mass
			for slot < g.k && (i+1 == len(g.group) || (float64(slot)+.5)*step <= end) {
				emit(c, step)
				slot++
			}
		}
	}
	return
}

type compactAuditRow struct {
	id      int
	samples [4]firsthit.Query
	want    [128]uint32
}

// Replay every positive bilinear tap of every public probe and a fixed
// stratified sample of the remaining domain, including unsupported rows.
func (c *compactFixture) uncompressed(t *testing.T) []compactAuditRow {
	a, e := &c.atlas, c.exchange
	geo, err := contactGeometry(c.parts, c.layout)
	if err != nil {
		t.Fatal(err)
	}
	seen := make([]bool, a.Width*a.Height)
	for _, v := range c.views {
		for _, q := range v.probes {
			q.Face = c.toPlayer[q.Face]
			pieceTransferTaps(a, q, func(at int, w matrix.Float) {
				if w > 0 {
					seen[at] = true
				}
			})
		}
	}
	var rows []compactAuditRow
	var covered, collapsed int
	for i, at := range a.Taps {
		if seen[at] {
			covered++
		} else if i%251 != 0 {
			continue
		}
		q := a.Queries[i]
		got, err := a.packetSamples(geo, i)
		if err != nil {
			t.Fatal(i, err)
		}
		if got == ([4]firsthit.Query{q, q, q, q}) {
			collapsed++
		} else {
			ref, _ := maskFootprint(t, a, geo, e, i)
			if ref != got {
				t.Fatal("footprint mismatch", i)
			}
		}
		rows = append(rows, compactAuditRow{id: i, samples: got})
	}
	t.Logf("probe support rows=%d additional sample=%d collapsed footprints=%d", covered, len(rows)-covered, collapsed)
	packets := e.packets(c.parts, false)
	var wg sync.WaitGroup
	for k := range 4 {
		wg.Go(func() {
			w, tmp := make([]float64, len(e.basis)), make([]float64, len(e.basis))
			for i := k; i < len(rows); i += 4 {
				clear(w)
				for _, q := range rows[i].samples {
					p, n, lift := e.data(q)
					o := p.Add(lift)
					clear(tmp)
					var total float64
					for j, target := range e.basis {
						d := e.positions[j].Subtract(o)
						if q.Face == target.Face || n.Dot(d) <= 0 || e.normals[j].Dot(d) >= 0 {
							continue
						}
						hit, ok := e.tree.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: 1.0001})
						if ok && hit.Prim == target.Face {
							tmp[j] = panelFactor(e.poly[j], cacheWorld(o), cacheWorld(n))
							total += tmp[j]
						}
					}
					scale := .25 / max(1, total)
					for j, m := range tmp {
						w[j] += m * scale
					}
				}
				rows[i].want = compactReferenceRow(packets, w)
			}
		})
	}
	wg.Wait()
	return rows
}

// Reject any geometry mismatch before consuming the first link. Let the
// production packer validate the bounded stream and read the packed words
// back from ordinary memory. No driver, Vulkan mapping or dispatch.
func (c *compactFixture) packed(t *testing.T, path, want string) (table, payload []uint32) {
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	h := sha256.New()
	r := bufio.NewReaderSize(io.TeeReader(f, h), 65536)
	read := func(out any) {
		if err := binary.Read(r, binary.LittleEndian, out); err != nil {
			t.Fatal(err)
		}
	}
	var key [32]byte
	read(&key)
	if key != c.key {
		t.Fatal("geometry key differs from player", key)
	}
	src, rebuilt := sha256.New(), sha256.New()
	a, err := ReadPrepared(io.TeeReader(r, src), len(c.srcFaces))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.atlas.WritePrepared(rebuilt); err != nil || !slices.Equal(src.Sum(nil), rebuilt.Sum(nil)) {
		t.Fatal("atlas diverged", err)
	}
	var n, words uint32
	read(&n)
	if int(n) != len(c.exchange.basis) || n != 65535 {
		t.Fatal("unexpected basis", n)
	}
	basis := make([]firsthit.Query, n)
	read(basis)
	if !slices.Equal(basis, c.exchange.basis) {
		t.Fatal("basis diverged")
	}
	read(&words)
	rows := len(a.Taps)
	if int(words) > 15_000_000-2*rows {
		t.Fatal("allocation exceeds association budget", words)
	}
	linkHash := sha256.New()
	stream := io.TeeReader(r, linkHash)
	var data []uint32
	fill := func(dst []uint32) error { return binary.Read(stream, binary.LittleEndian, dst) }
	allocate := func(n int) []uint32 { data = make([]uint32, n); return data }
	err = firsthit.PackCompressedTransfer(c.exchange.faces, firstMaterials(c.donors), basis, a.Taps, a.Width, a.Height, int(words), fill, allocate)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.ReadByte(); err != io.EOF {
		t.Fatal("trailing bytes or read error", err)
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != want {
		t.Fatalf("unexpected SHA256 %s want %s", got, want)
	}
	m := data[2*a.Width*a.Height:][:12]
	start, end, scratch := int(m[7]), int(m[8]), int(m[9])
	if m[0] != n || int(m[1]) != rows || int(m[3]) != len(c.srcFaces) || m[10] != 128 || m[11] != words ||
		end-start != rows+int(words) || !slices.Equal(data[end:scratch], a.Taps) || len(data) != scratch+4*(1+int(n)) {
		t.Fatal("unexpected packet header", m)
	}
	h.Reset()
	for i := start; i < end; i += 16384 {
		binary.Write(h, binary.LittleEndian, data[i:min(i+16384, end)])
	}
	if !slices.Equal(h.Sum(nil), linkHash.Sum(nil)) {
		t.Fatal("packed payload changed")
	}
	// Check the player basis order, normals, lifted origins and current
	// vertex reflectance against chartcheck's material representation.
	for i, q := range basis {
		pos, n, lift := c.exchange.data(q)
		expected := [5]matrix.Vec3{pos, n, pos.Add(lift), c.donors[q.Face].reflectance(q.U, q.V), {}}
		for j, v := range expected {
			for k, x := range v {
				got := math.Float32frombits(data[int(m[6])+15*i+3*j+k])
				if got != float32(x) && (j != 3 || !(math.Abs(float64(got)-float64(x)) <= 2e-7)) {
					t.Fatal("packed donor", i, j, k, got, x)
				}
			}
		}
	}
	t.Logf("sha256=%s atlas=%x basis=%d rows=%d connectivity=%d packedDeviceWordsBytes=%d", want, src.Sum(nil), n, rows, 4*(int(words)+2*rows), 4*len(data))
	return data[start : start+rows], data[start+rows : end]
}

// Every 5:6 mass is an exact multiple of 2^-36. Require the represented
// gain, including every repeat, to be at most one without any epsilon.
func compactMass(word uint32) float64 {
	m, e := word>>21&63, int(word>>27)
	if e == 0 {
		return float64(m) * 0x1p-36
	}
	return math.Ldexp(1+float64(m)/64, e-31)
}

func auditCompactWords(t *testing.T, table, payload []uint32, reference []compactAuditRow) {
	var words [128]uint32
	var cursor, checked, terms, members, repeated, empty int
	var peak float64
	for i, desc := range table {
		if int(desc&0xffffff) != cursor {
			t.Fatal("unexpected row offset", i)
		}
		var gain float64
		for j := range words {
			v := storageLane(payload, desc, j)
			words[j] = v
			if v == 0 {
				continue
			}
			mask := v >> 13 & 255
			mass := compactMass(v)
			if mask == 0 || !(mass > 0 && mass <= 1) || 8*int(v&8191)+bits.Len32(mask) > 65535 {
				t.Fatal("invalid decoded link", i, j, v)
			}
			terms++
			members += bits.OnesCount32(mask)
			gain += mass
		}
		if gain > 1 {
			t.Fatal("row gain", i, gain)
		}
		if gain == 0 {
			empty++
		}
		peak = max(peak, gain)
		if checked < len(reference) && reference[checked].id == i {
			if words != reference[checked].want {
				for j, v := range words {
					if v != reference[checked].want[j] {
						t.Fatalf("row=%d slot=%d decoded=%08x independent=%08x", i, j, v, reference[checked].want[j])
					}
				}
			}
			checked++
		}
		// The reference encoder predates the production row codec.
		code, p := storageParallel(words[:], false)
		if c, r := storageParallel(words[:], true); c != 0 && len(r) < len(p) {
			code, p = c, r
			repeated++
		}
		if desc>>24 != code || !slices.Equal(payload[cursor:cursor+len(p)], p) {
			t.Fatal("noncanonical re-encoding", i)
		}
		cursor += len(p)
	}
	if cursor != len(payload) || checked != len(reference) || checked == 0 {
		t.Fatal("incomplete row audit")
	}
	t.Logf("rank-decode and re-encode=%d slots independent geometry replay=%d rows (%d slots) nonzero terms=%d members=%d repeat rows=%d empty=%d peakGain=%.12g", 128*len(table), checked, 128*checked, terms, members, repeated, empty, peak)
}

func compactGather(payload []uint32, desc uint32, signal []matrix.Vec3) (rgb matrix.Vec3) {
	for i := range 128 {
		v := storageLane(payload, desc, i)
		if v == 0 {
			continue
		}
		mask, start := v>>13&255, 8*int(v&8191)
		w := matrix.Float(compactMass(v)) / matrix.Float(bits.OnesCount32(mask))
		var block matrix.Vec3
		for ; mask != 0; mask &= mask - 1 {
			block.AddAssign(signal[start+bits.TrailingZeros32(mask)])
		}
		rgb.AddAssign(block.Scale(w))
	}
	return
}

func compactPublish(t *testing.T, v matrix.Vec3) (out matrix.Vec3) {
	for i, x := range v {
		h, ok := textures.PackHalf(float32(x))
		if !ok || x < 0 {
			t.Fatal("invalid atlas value", v)
		}
		e, m := int(h>>10), int(h&1023)
		if e != 0 {
			m += 1024
		}
		out[i] = matrix.Float(math.Ldexp(float64(m), max(e, 1)-25))
	}
	return
}

// Inspect spatial and angular loss at the same public probes. Use the exact
// original chart reference for the denominator, then compare rays at single
// taps, rays over four strata, all projected donors, and the saved packets.
// Missing support stays at zero in every estimate. No renormalization.
func (c *compactFixture) attribute(t *testing.T, v compactView, ref []chartref.Estimate, packed []matrix.Vec3, rows []int) {
	a, e := &c.atlas, c.exchange
	lamp, _ := visibleLamp("nocturne", v.tick)
	geo, err := contactGeometry(c.parts, c.layout)
	if err != nil {
		t.Fatal(err)
	}
	toSource := make([]int, len(e.faces))
	for j, i := range c.toPlayer {
		toSource[i] = j
	}
	point := func(q firsthit.Query) chartref.Query {
		p, _, _ := e.data(q)
		return chartref.Query{Face: toSource[q.Face], Position: p}
	}
	ids := map[int]int{}
	var taps, children []chartref.Query
	var strata []firsthit.Query
	for _, q := range v.probes {
		q.Face = c.toPlayer[q.Face]
		pieceTransferTaps(a, q, func(at int, w matrix.Float) {
			if _, ok := ids[at]; ok || w == 0 || rows[at] == 0 {
				return
			}
			ids[at] = len(taps)
			row := rows[at] - 1
			taps = append(taps, point(a.Queries[row]))
			set, err := a.packetSamples(geo, row)
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range set {
				strata = append(strata, s)
				children = append(children, point(s))
			}
		})
	}
	rho := func(i int, u, v matrix.Float) matrix.Vec3 { return c.srcDonors[i].reflectance(u, v) }
	rays := func(q []chartref.Query, n int, seed uint64) []chartref.Estimate {
		r, err := chartref.Evaluate(c.srcFaces, []incident.Source{lamp}, rho, q, n, seed)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	centers := rays(taps, 16384, 0xc5bf1cb2)
	footprint := rays(children, 4096, 0xc5bf1cb3)
	dense := e.integrate(t, strata, lamp, nil)
	var stats [4]reflectorStats
	var worst float64
	var worstID int
	var detail string
	for j, q := range v.probes {
		albedo := visibleAlbedo(q, c.srcFaces[q.Face], &c.srcDonors[q.Face])
		q.Face = c.toPlayer[q.Face]
		var rgb [4]matrix.Vec3
		rgb[3] = packed[j]
		pieceTransferTaps(a, q, func(at int, w matrix.Float) {
			i, ok := ids[at]
			if !ok || w == 0 {
				return
			}
			rgb[0].AddAssign(centers[i].RGB.Scale(w))
			for l := range 4 {
				rgb[1].AddAssign(footprint[4*i+l].RGB.Scale(w * .25))
				rgb[2].AddAssign(dense[4*i+l].RGB.Scale(w * .25))
			}
		})
		var values [4]float64
		var truth float64
		for k, value := range rgb {
			before := stats[k].err
			stats[k].add(ref[j], value, albedo, v.weights[j], 0, 0)
			values[k] = stats[k].err.estimate - before.estimate
			truth = stats[k].err.truth - before.truth
		}
		if delta := math.Abs(values[3] - truth); delta > worst {
			worst, worstID = delta, j
			detail = fmt.Sprintf("face=%d truth=%.7g center/four/dense/packet=%.7g", q.Face, truth, values)
		}
	}
	var mode [4]string
	for k, s := range stats {
		mode[k] = fmt.Sprintf("%.3f/%.3f/%d", 100*s.err.estimate/s.err.truth, 100*s.err.absolute/s.err.truth, s.lost)
	}
	t.Logf("diagnostic tick=%d taps=%d center/four/dense/packet brightness%%/NMAE%%/lost=%v worst probe=%d share=%.3f%% %s", v.tick, len(taps), mode, worstID, 100*worst/stats[3].err.truth, detail)
}

// Use exactly TestPieceLight's 16384 rays, seed and pixel weights. Repeat
// its fixed tick 12 check at every sparse pose and test the public return.
// The atlas itself is RGB16F. Sampling and receiver response are linear.
func (c *compactFixture) score(t *testing.T, table, payload []uint32, full bool) {
	a := &c.atlas
	rows := make([]int, a.Width*a.Height)
	for i, at := range a.Taps {
		rows[at] = i + 1
	}
	rho := func(i int, u, v matrix.Float) matrix.Vec3 { return c.srcDonors[i].reflectance(u, v) }
	var total reflectorStats
	var missing, misses, black, dark int
	var peak float64
	var first []matrix.Vec3
	for _, view := range c.views {
		tick := view.tick
		lamp, power := visibleLamp("nocturne", tick)
		lights := []incident.Source{lamp}
		signal := c.exchange.signals(t, lamp, nil)
		if full && (tick == 12 || tick == 325 || tick == 361 || tick == 372) {
			atlas := make([]matrix.Vec3, len(table))
			lit := 0
			for i, desc := range table {
				atlas[i] = compactPublish(t, compactGather(payload, desc, signal))
				if atlas[i] != (matrix.Vec3{}) {
					lit++
				}
			}
			t.Logf("full atlas tick=%d lit=%d/%d", tick, lit, len(table))
			if (lit == 0) != (power == 0) {
				t.Fatal("stale or dark publication", tick)
			}
			if tick == 12 {
				first = atlas
			}
			if tick == 372 && !slices.Equal(first, atlas) {
				t.Fatal("atlas changed on return")
			}
		}
		if power == 0 {
			lights = nil
		}
		ref, err := chartref.Evaluate(c.srcFaces, lights, rho, view.probes, 16384, 0xc5be3741)
		if err != nil {
			t.Fatal(tick, err)
		}
		var s reflectorStats
		var fp32 visibleError
		var sumSigma2 float64
		packed := make([]matrix.Vec3, len(ref))
		for i, q := range view.probes {
			albedo := visibleAlbedo(q, c.srcFaces[q.Face], &c.srcDonors[q.Face])
			q.Face = c.toPlayer[q.Face]
			var value, raw matrix.Vec3
			var sum matrix.Float
			pieceTransferTaps(a, q, func(at int, weight matrix.Float) {
				if weight == 0 || rows[at] == 0 {
					return
				}
				rgb := compactGather(payload, table[rows[at]-1], signal)
				raw.AddAssign(rgb.Scale(weight))
				value.AddAssign(compactPublish(t, rgb).Scale(weight))
				sum += weight
			})
			if matrix.Abs(sum-1) > 1e-6 {
				missing++
				t.Logf("missing tick=%d probe=%d face=%d p=%v root=%x owner=%x", tick, i, q.Face, q.Position, a.Regions.Roots[q.Face], a.owner(uint32(q.Face), q.Position, nil))
			}
			if power == 0 && (raw != (matrix.Vec3{}) || value != (matrix.Vec3{})) {
				t.Fatal("nonzero blackout", tick, i)
			}
			if ref[i].RGB[0] > 0 && value[0] == 0 {
				t.Logf("lost tick=%d probe=%d face=%d weight=%d support=%g ref=%v se=%v raw=%v", tick, i, q.Face, view.weights[i], sum, ref[i].RGB, ref[i].StdErr, raw)
			}
			fp32.add(ref[i], chartref.Estimate{RGB: raw}, albedo, view.weights[i])
			packed[i] = value
			before := s.err.noise
			s.add(ref[i], value, albedo, view.weights[i], 0, 0)
			// Bound correlated RGB per probe, treating the independent
			// randomized query replicates as independent across probes.
			sigma := s.err.noise - before
			sumSigma2 += sigma * sigma
			total.add(ref[i], value, albedo, view.weights[i], 0, 0)
		}
		if power == 0 {
			black++
			continue
		}
		if s.err.truth <= 0 {
			dark++
			t.Logf("tick=%d dark reference estimate=%g", tick, s.err.estimate)
			continue
		}
		ratio, errY := s.err.estimate/s.err.truth, s.err.absolute/s.err.truth
		miss := s.lost != 0 || errY > .15 || ratio < .95 || ratio > 1.05
		if miss {
			misses++
		}
		peak = max(peak, errY)
		t.Logf("tick=%d probes=%d pixels=%d lost=%d/%d Y=%.10g/%.10g brightness=%.4f%% Y_NMAE=%.4f%% meanSE=%.4f%% rmsSE=%.4f%% fp32=%.4f%%/%.4f%% miss=%v",
			tick, s.queries, s.pixels, s.lost, s.positive, s.err.estimate/float64(s.pixels), s.err.truth/float64(s.pixels), 100*ratio, 100*errY, 100*s.err.noise/s.err.truth, 100*math.Sqrt(sumSigma2)/s.err.truth, 100*fp32.estimate/fp32.truth, 100*fp32.absolute/fp32.truth, miss)
		if os.Getenv("KAIJU_GI_COMPACT_DIAGNOSTIC") == "1" && (miss || tick == 12) && tick < 370 {
			c.attribute(t, view, ref, packed, rows)
		}
	}
	t.Logf("views=%d black=%d dark=%d misses=%d peakNMAE=%.4f%% missingSupport=%d positiveLost=%d/%d aggregate brightness=%.4f%% NMAE=%.4f%%", len(c.views), black, dark, misses, 100*peak, missing, total.lost, total.positive, 100*total.err.estimate/total.err.truth, 100*total.err.absolute/total.err.truth)
	if black != 3 || dark != 0 || misses != 0 || missing != 0 || total.positive == 0 {
		t.Error("Nocturne sparse tour outside development screen")
	}
}
func TestCompactNocturneReference(t *testing.T) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_PLACEMENTS")
	input, expected := os.Getenv("KAIJU_GI_PREPARED"), os.Getenv("KAIJU_GI_PREPARED_SHA256")
	if dir == "" || path == "" || matrix.FloatBits != 32 {
		t.Skip("requires FP32 public Nocturne fixture and game placement export")
	}
	t.Setenv("KAIJU_GI_PANEL_CUT", "")
	t.Setenv("KAIJU_GI_SUBPANELS", "")
	c := newCompactFixture(t, dir, path)
	if input == "" {
		// Before the player finishes writing, the uncompressed reference
		// alone can falsify the proposed quality ceiling. No file is read.
		if os.Getenv("KAIJU_GI_COMPACT_ORACLE") != "1" {
			t.Skip("requires completed selector 17 stream")
		}
		t.Log("independent geometry-only oracle, no player artifact")
		sample := c.uncompressed(t)
		table := make([]uint32, len(c.atlas.Taps))
		var payload []uint32
		for _, row := range sample {
			code, p := storageParallel(row.want[:], false)
			table[row.id] = code<<24 | uint32(len(payload))
			payload = append(payload, p...)
		}
		c.score(t, table, payload, false)
		return
	}
	if len(expected) != 64 {
		t.Fatal("requires the writer's SHA256")
	}
	table, payload := c.packed(t, input, expected)
	auditCompactWords(t, table, payload, c.uncompressed(t))
	c.score(t, table, payload, true)
}

// Falsify whether the dominant loss comes from receiver visibility or
// evaluating donor illumination once over a large projected patch. Hold
// the same receiver footprint and use all donors, with no packet fit.
func TestCompactNocturneDonorAttribution(t *testing.T) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_PLACEMENTS")
	if dir == "" || path == "" || matrix.FloatBits != 32 || os.Getenv("KAIJU_GI_COMPACT_DIAGNOSTIC") != "1" {
		t.Skip("requires Nocturne diagnostic inputs")
	}
	t.Setenv("KAIJU_GI_PANEL_CUT", "")
	t.Setenv("KAIJU_GI_SUBPANELS", "")
	c := newCompactFixture(t, dir, path)
	e, a := c.exchange, &c.atlas
	e.refine(t, firstMaterials(c.donors))
	geo, err := contactGeometry(c.parts, c.layout)
	if err != nil {
		t.Fatal(err)
	}
	ids := make(map[int]int)
	for i, at := range a.Taps {
		ids[int(at)] = i
	}
	targets := map[int]int{10: 12, 12: 9, 31: 9, 61: 26, 91: 32, 121: 23, 123: 20, 124: 20, 303: 28, 324: 19}
	for _, v := range c.views {
		j, ok := targets[v.tick]
		if !ok {
			continue
		}
		q := v.probes[j]
		lamp, _ := visibleLamp("nocturne", v.tick)
		ref, err := chartref.Evaluate(c.srcFaces, []incident.Source{lamp}, func(i int, u, v matrix.Float) matrix.Vec3 { return c.srcDonors[i].reflectance(u, v) }, []chartref.Query{q}, 16384, 0xc5be3741)
		if err != nil {
			t.Fatal(err)
		}
		albedo := visibleAlbedo(q, c.srcFaces[q.Face], &c.srcDonors[q.Face])
		q.Face = c.toPlayer[q.Face]
		light := e.signals(t, lamp, nil)
		var child [4][]matrix.Vec3
		for i, x := range e.children {
			child[i] = x.signals(t, lamp, nil)
		}
		var y [5]float64
		pieceTransferTaps(a, q, func(at int, bilinear matrix.Float) {
			if bilinear == 0 {
				return
			}
			qs, err := a.packetSamples(geo, ids[at])
			if err != nil {
				t.Fatal(err)
			}
			for _, sample := range qs {
				p, n, lift := e.data(sample)
				o := p.Add(lift)
				weight := func(x *panelExchange, id int) float64 {
					if sample.Face == x.basis[id].Face {
						return 0
					}
					d := x.positions[id].Subtract(o)
					if n.Dot(d) <= 0 || x.normals[id].Dot(d) >= 0 {
						return 0
					}
					h, ok := x.tree.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: 1.0001})
					if !ok || h.Prim != x.basis[id].Face {
						return 0
					}
					return panelFactor(x.poly[id], cacheWorld(o), cacheWorld(n))
				}
				var parent, sub float64
				var rgb [5]contactPoint
				for i := range e.basis {
					w := weight(e, i)
					parent += w
					rgb[0] = rgb[0].Add(cacheWorld(light[i]).Scale(w))
					for k, x := range e.children {
						z := weight(x, i)
						sub += z
						rgb[1] = rgb[1].Add(cacheWorld(light[i]).Scale(z))
						rgb[2] = rgb[2].Add(cacheWorld(child[k][i]).Scale(z))
						if light[i] == (matrix.Vec3{}) {
							rgb[3] = rgb[3].Add(cacheWorld(child[k][i]).Scale(z))
						}
						if child[k][i] == (matrix.Vec3{}) {
							rgb[4] = rgb[4].Add(cacheWorld(light[i]).Scale(z))
						}
					}
				}
				for k, x := range rgb {
					m := sub
					if k == 0 {
						m = parent
					}
					for channel, luma := range [3]float64{.2126, .7152, .0722} {
						y[k] += x[channel] * float64(albedo[channel]) * luma * float64(v.weights[j]) * float64(bilinear) * .25 / max(1, m)
					}
				}
			}
		})
		var r visibleError
		r.add(ref[0], chartref.Estimate{}, albedo, v.weights[j])
		t.Logf("tick=%d probe=%d face=%d truthY=%.5g±%.3g parent=%.5g childVisibility=%.5g childRelit=%.5g newFromBlack=%.5g lostToBlack=%.5g", v.tick, j, q.Face, r.truth, r.noise, y[0], y[1], y[2], y[3], y[4])
	}
}
