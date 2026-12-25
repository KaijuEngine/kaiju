//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"math/bits"
	"os"
	"runtime"
	"slices"
	"sync"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// Same public controls as TestHitGalleryReference. Process all lamp
// poses together to avoid storing the full receiver-by-donor matrix.
// Each pose has its own two-sided shadow tests and FP32 reduction.
var balancePoses = [...][2]int{{12, 0}, {110, 4781}, {120, 5043}, {130, 5476}, {140, 7178}, {294, 4276}, {304, 3661}, {314, 3536}, {324, 3422}, {325, 0}, {361, 0}, {0, 0}, {12, 0}}

type balanceEndpoint struct {
	p     matrix.Vec3
	id    int
	light [len(balancePoses)]matrix.Vec3
}

type balanceReplay struct {
	*areaWorld
	pointPhase bool
	verm       []bool
	density    []matrix.Float
	points     []balanceEndpoint
	lamps      [len(balancePoses)]incident.Source
}

func (b *balanceReplay) endpoint(i int, u, v matrix.Float) balanceEndpoint {
	f := b.faces[i].P
	p := f[0].Add(f[1].Subtract(f[0]).Scale(u)).Add(f[2].Subtract(f[0]).Scale(v))
	s := balanceEndpoint{id: i, p: p}
	rho := b.rho(i, u, v)
	if rho == (matrix.Vec3{}) {
		return s
	}
	o := p.Add(b.lifts[i])
	for j, l := range b.lamps {
		if l.Radiance == (matrix.Vec3{}) {
			continue
		}
		d := l.Position.Subtract(p)
		r := d.Length()
		if r == 0 {
			continue
		}
		cos := min(1, b.normals[i].Dot(d.Scale(1/r)))
		if cos <= 0 || b.tree.IsOccluded(tinybvh.Ray{Origin: o, Direction: l.Position.Subtract(o), Limit: 1}) {
			continue
		}
		att := 1 / max(.0001, l.Constant+r*(l.Linear+r*l.Quadratic))
		s.light[j] = l.Radiance.Scale(cos * att * (1 / math.Pi)).Multiply(rho)
	}
	return s
}

func balanceWorld(t *testing.T, w *reflectorWorld, from []int) (*balanceReplay, []float64, float64) {
	b := &balanceReplay{density: make([]matrix.Float, len(from))}
	var faces []incident.Triangle
	var donors []visibleDonor
	var area []float64
	var total float64
	for _, id := range from {
		faces = append(faces, w.faces[id])
		donors = append(donors, w.donors[id])
		b.verm = append(b.verm, w.names[id] == "Vermilion")
		f := w.faces[id].P
		a := .5 * float64(f[1].Subtract(f[0]).Cross(f[2].Subtract(f[0])).Length())
		area = append(area, a)
		total += a
	}
	b.areaWorld = newAreaWorld(t, faces, donors)
	for i, pose := range balancePoses {
		if pose[0] == 0 {
			continue
		}
		l, _ := visibleLamp("gallery", pose[0])
		if l.Kind != incident.PointSource || l.ClusterRange != 0 {
			t.Fatal("expected unbounded point")
		}
		b.lamps[i] = l
	}
	return b, area, total
}

// Construct the fixed 1,984 point proposal independently, including
// singletons, using player order for both cumulative area and scramble.
func newBalanceReplay(t *testing.T, w *reflectorWorld, from []int) *balanceReplay {
	b, area, total := balanceWorld(t, w, from)
	const count = 64 * 31
	single, red, litRed := 0, 0, 0
	var prefix float64
	for i, a := range area {
		prefix += a
		n := 1 + i + int(math.Round(prefix/total*float64(count-len(area)))) - len(b.points)
		if n <= 0 {
			t.Fatal("empty proposal", i)
		}
		b.density[i] = matrix.Float(float64(n) / a)
		if n == 1 {
			single++
		}
		for k := range n {
			r := math.Sqrt((float64(k) + .5) / float64(n))
			s := (float64((bits.Reverse32(uint32(k))^(uint32(i)*0x9e3779b9))>>8) + .5) * 0x1p-24
			u, v := matrix.Float(r*s), matrix.Float(r*(1-s))
			if n == 1 {
				u, v = 1./3, 1./3
			}
			x := b.endpoint(i, u, v)
			if b.verm[i] {
				red++
				if x.light[1][0] > 0 {
					litRed++
				}
			}
			b.points = append(b.points, x)
		}
	}
	if len(b.points) != count {
		t.Fatal("proposal size", len(b.points))
	}
	t.Logf("player faces=%d areaPoints=%d singletons=%d Vermilion points=%d litAt110=%d", len(area), len(b.points), single, red, litRed)
	return b
}

func (b *balanceReplay) weight(delta, n matrix.Vec3, id int) matrix.Float {
	r2 := delta.LengthSquared()
	if r2 <= 0 {
		return 0
	}
	a := max(0, n.Dot(delta)) * max(0, -b.normals[id].Dot(delta)) / r2
	if a <= 0 {
		return 0
	}
	return a / (32*a + math.Pi*r2*b.density[id])
}

type balanceSum struct {
	rgb, black matrix.Vec3
	angularRed matrix.Float
}
type balanceLane struct {
	sum  [len(balancePoses)]balanceSum
	gain matrix.Float
}

func (l *balanceLane) accumulate(s *balanceEndpoint, weight matrix.Float, verm, angular bool) {
	// Black, blocked lamp segments and the disabled control all retain
	// the same positive geometric gain as any lit member.
	l.gain += weight
	for j, x := range s.light {
		c := x.Scale(weight)
		l.sum[j].rgb.AddAssign(c)
		if !verm {
			l.sum[j].black.AddAssign(c)
		} else if angular {
			l.sum[j].angularRed += c[0]
		}
	}
}

type balanceRow struct {
	receiver                      chartref.Query
	result                        balanceLane
	area, angular, blocked, black int
	tiles                         int
}

func (b *balanceReplay) evaluate(row int, q incident.SurfaceQuery, from []int) balanceRow {
	id := int(q.Face)
	f := b.faces[id].P
	p := f[0].Add(f[1].Subtract(f[0]).Scale(q.U)).Add(f[2].Subtract(f[0]).Scale(q.V))
	n, o := b.normals[id], p.Add(b.lifts[id])
	out := balanceRow{receiver: chartref.Query{Face: from[id], Position: p}}
	var lanes [64]balanceLane
	if len(b.points) == 6144 {
		b.cubatureMask(o, n, &out, &lanes)
	} else {
		for j := range b.points {
			x := &b.points[j]
			d := x.p.Subtract(o)
			weight := b.weight(d, n, x.id)
			if weight == 0 {
				continue
			}
			h, hit := b.tree.Intersect(tinybvh.Ray{Origin: o, Direction: d.Normal(), Limit: 4e6})
			if !hit || int(h.Prim) != x.id {
				out.blocked++
				continue
			}
			lanes[j%64].accumulate(x, weight, b.verm[x.id], false)
			out.area++
			if x.light[0] == (matrix.Vec3{}) {
				out.black++
			}
		}
	}
	axis := matrix.Vec3{1, 0, 0}
	if matrix.Abs(n[0]) > .8 {
		axis = matrix.Vec3Up()
	}
	u := axis.Cross(n).Normal()
	v := n.Cross(u)
	phase := uint32(row) * 0x9e3779b9
	if b.pointPhase {
		phase = cubaturePhase(p)
	}
	for k := range 32 {
		z := (matrix.Float(k) + .5) / 32
		a := matrix.Float((bits.Reverse32(uint32(k))^phase)>>8) * (2 * math.Pi / (1 << 24))
		d := u.Scale(matrix.Cos(a)).Add(v.Scale(matrix.Sin(a))).Scale(matrix.Sqrt(z)).Add(n.Scale(matrix.Sqrt(1 - z)))
		h, hit := b.tree.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: 4e6})
		if !hit || b.normals[h.Prim].Dot(d) >= 0 {
			continue
		}
		x := b.endpoint(int(h.Prim), h.U, h.V)
		weight := b.weight(x.p.Subtract(o), n, x.id)
		lanes[k].accumulate(&x, weight, b.verm[x.id], true)
		out.angular++
		if x.light[0] == (matrix.Vec3{}) {
			out.black++
		}
	}
	for width := 32; width > 0; width /= 2 {
		for i := range width {
			left, right := &lanes[i], &lanes[i+width]
			left.gain += right.gain
			for j := range left.sum {
				a, c := &left.sum[j], &right.sum[j]
				a.rgb.AddAssign(c.rgb)
				a.black.AddAssign(c.black)
				a.angularRed += c.angularRed
			}
		}
	}
	out.result = lanes[0]
	denom := max(1, out.result.gain)
	for j := range out.result.sum {
		s := &out.result.sum[j]
		s.rgb = s.rgb.Shrink(denom)
		s.black = s.black.Shrink(denom)
		s.angularRed /= denom
	}
	return out
}

func TestBalanceGalleryReference(t *testing.T) {
	dir, path, placements := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_INTERVAL_INPUT"), os.Getenv("KAIJU_GI_GALLERY_PLACEMENTS")
	if dir == "" || path == "" || placements == "" || matrix.FloatBits != 32 {
		t.Skip("requires Gallery ring and public charts")
	}
	w := newReflectorWorld(t, dir)
	a, from, to := hitGalleryGeometry(t, dir, path, placements)
	b := newBalanceReplay(t, w, from)
	runBalanceGallery(t, dir, w, a, from, to, b, "balance", "hiddenBalanceRing16F")
}

func runBalanceGallery(t *testing.T, dir string, w *reflectorWorld, a PieceAtlas, from, to []int, b *balanceReplay, label, hiddenLabel string) {
	rows := make([]balanceRow, len(a.Queries))
	workers := min(4, runtime.GOMAXPROCS(0))
	var wg sync.WaitGroup
	for worker := range workers {
		wg.Go(func() {
			for i := worker; i < len(rows); i += workers {
				rows[i] = b.evaluate(i, a.Queries[i], from)
			}
		})
	}
	wg.Wait()
	if b.pointPhase {
		cubaturePoolAudit(t, rows)
	} else if len(b.points) == 6144 {
		cubatureAudit(t, rows)
	}
	area, angular, blocked, black, capped := 0, 0, 0, 0, 0
	var peak matrix.Float
	for _, r := range rows {
		area += r.area
		angular += r.angular
		blocked += r.blocked
		black += r.black
		peak = max(peak, r.result.gain)
		if r.result.gain > 1 {
			capped++
		}
	}
	if black == 0 || capped == 0 || !(peak >= 1 && peak < math.MaxFloat32) {
		t.Fatal("unexercised gain", black, capped, peak)
	}
	t.Logf("pairs=%d visibleArea=%d occludedArea=%d frontAngular=%d blackTermsAt12=%d cappedRows=%d peakGain=%g", len(rows)*len(b.points), area, blocked, angular, black, capped, peak)
	rowFor := make([]int, a.Width*a.Height)
	for i, at := range a.Taps {
		rowFor[at] = i + 1
	}
	var first []uint32
	var hidden reflectorStats
	for pose, pair := range balancePoses {
		tick, count := pair[0], pair[1]
		lamp := b.lamps[pose]
		values, control := make([]matrix.Vec3, len(rows)), make([]matrix.Vec3, len(rows))
		for i, r := range rows {
			v := r.result.sum[pose]
			values[i], control[i] = v.rgb, v.black
		}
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
			for i := 0; i < len(rows); i += 251 {
				probes = append(probes, rows[i].receiver)
			}
			exact, err := chartref.Evaluate(w.faces, lights, w.rho, probes, 16384, 0xc5be3741)
			if err != nil {
				t.Fatal(err)
			}
			var raw reflectorStats
			for i, q := range probes {
				raw.add(exact[i], values[i*251], visibleAlbedo(q, w.faces[q.Face], &w.donors[q.Face]), 1, 0, 0)
			}
			hitGalleryScore(t, label+"Raw", tick, raw)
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
		var stats reflectorStats
		var red32, angular32 float64
		missing := 0
		for i, q := range probes {
			albedo := visibleAlbedo(q, w.faces[q.Face], &w.donors[q.Face])
			q.Face = to[q.Face]
			var sum matrix.Vec3
			var weight matrix.Float
			pieceTransferTaps(&a, q, func(at int, f matrix.Float) {
				if f <= 0 {
					return
				}
				weight += f
				rgb := packetPublished(pixels, at)
				if dark != nil {
					rgb = rgb.Subtract(packetPublished(dark, at))
					id := rowFor[at] - 1
					if id < 0 {
						t.Fatal("unmapped hidden tap", at)
					}
					k := float64(weights[i]) * float64(f)
					red32 += k * float64(values[id][0]-control[id][0])
					angular32 += k * float64(rows[id].result.sum[pose].angularRed)
				}
				sum.AddAssign(rgb.Scale(f))
			})
			if weight == 0 {
				missing++
			}
			stats.add(ref[i], sum, albedo, weights[i], 0, 0)
			if dark != nil {
				hidden.add(ref[i], sum, albedo, weights[i], 0, 0)
			}
		}
		if dark != nil {
			t.Logf("tick=%d hiddenRvsRef area=%.3f%% angular=%.3f%% missingAddresses=%d", tick, 100*(red32-angular32)/stats.ref, 100*angular32/stats.ref, missing)
		} else if b.pointPhase {
			t.Logf("tick=%d missingAddresses=%d", tick, missing)
		}
		hitGalleryScore(t, label+"Ring16F", tick, stats)
	}
	hitGalleryScore(t, hiddenLabel, 8, hidden)
}
