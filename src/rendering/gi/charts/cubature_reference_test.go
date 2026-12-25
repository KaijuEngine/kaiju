//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"encoding/json"
	"math"
	"math/bits"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// Reconstruct the 2,048 equal-weight-within-face cells by longest-edge
// splitting, without reading any of the player's donor or visibility data.
func newCubatureReplay(t *testing.T, w *reflectorWorld, from []int) *balanceReplay {
	b, area, total := balanceWorld(t, w, from)
	type cell struct {
		corners [3]cacheUV
		n       int
	}
	var prefix float64
	prev, red, lit := 0, 0, 0
	for id, a := range area {
		prefix += a
		next := id + 1 + int(math.Round(prefix/total*float64(2048-len(area))))
		num := next - prev
		prev = next
		b.density[id] = matrix.Float(float64(3*num) / a)
		f := b.faces[id].P
		p := func(v cacheUV) matrix.Vec3 {
			return f[0].Add(f[1].Subtract(f[0]).Scale(matrix.Float(v[0]))).Add(f[2].Subtract(f[0]).Scale(matrix.Float(v[1])))
		}
		work := []cell{{[3]cacheUV{{0, 0}, {1, 0}, {0, 1}}, num}}
		for len(work) > 0 {
			cur := work[len(work)-1]
			work = work[:len(work)-1]
			v := cur.corners
			if cur.n == 1 {
				for j := range v {
					uv := v[j].Scale(4).Add(v[(j+1)%3]).Add(v[(j+2)%3]).Scale(1. / 6)
					x := b.endpoint(id, matrix.Float(uv[0]), matrix.Float(uv[1]))
					b.points = append(b.points, x)
					if b.verm[id] {
						red++
						if x.light[1][0] > 0 {
							lit++
						}
					}
				}
				continue
			}
			longest := matrix.Float(-1)
			edge := 0
			for j := range v {
				d := p(v[j]).Subtract(p(v[(j+1)%3])).LengthSquared()
				if d > longest {
					longest, edge = d, j
				}
			}
			u, v1, w := v[edge], v[(edge+1)%3], v[(edge+2)%3]
			k := cur.n / 2
			cut := u.Add(v1.Subtract(u).Scale(float64(k) / float64(cur.n)))
			work = append(work, cell{[3]cacheUV{cut, v1, w}, cur.n - k}, cell{[3]cacheUV{u, cut, w}, k})
		}
		if len(b.points) != 3*next {
			t.Fatal("cell count", id)
		}
	}
	if len(b.points) != 6144 {
		t.Fatal("proposal size", len(b.points))
	}
	t.Logf("cubature nodes=%d red=%d litAt110=%d", len(b.points), red, lit)
	return b
}

// Build the complete geometric mask independently, compact stable nonempty
// blocks, then check that XORing every consumed bit leaves no residual.
// An overflowing row streams all entries and must be rebuilt next relight.
func (b *balanceReplay) cubatureMask(o, n matrix.Vec3, out *balanceRow, lanes *[64]balanceLane) {
	var source, entries [256]uint32
	for i := range b.points {
		x := &b.points[i]
		d := x.p.Subtract(o)
		if d.Dot(n) <= 0 || d.Dot(b.normals[x.id]) >= 0 {
			continue
		}
		h, hit := b.tree.Intersect(tinybvh.Ray{Origin: o, Direction: d.Normal(), Limit: 4e6})
		if !hit || int(h.Prim) != x.id {
			out.blocked++
			continue
		}
		source[i/24] |= 1 << (i % 24)
		out.area++
	}
	for block, mask := range source {
		if mask != 0 {
			entries[out.tiles] = uint32(block)<<24 | mask
			out.tiles++
		}
	}
	for i := out.tiles; i < 64; i++ {
		entries[i] = 0x01000000
	}
	if entries[0] == 0 {
		panic("cold row marker retained")
	}
	for k, entry := range entries[:max(64, out.tiles)] {
		block := int(entry >> 24)
		mask := entry & 0xffffff
		source[block] ^= mask
		for mask != 0 {
			j := bits.TrailingZeros32(mask)
			x := &b.points[24*block+j]
			weight := b.weight(x.p.Subtract(o), n, x.id)
			lanes[k%64].accumulate(x, weight, b.verm[x.id], false)
			if x.light[0] == (matrix.Vec3{}) {
				out.black++
			}
			mask &= mask - 1
		}
	}
	if source != ([256]uint32{}) {
		panic("area mask lost a visible member")
	}
}

func cubatureAudit(t *testing.T, rows []balanceRow) {
	var overflow, empty, tiles, peak, visible, blocked, overTiles, overRows int
	for _, r := range rows {
		tiles += r.tiles
		peak = max(peak, r.tiles)
		if r.tiles == 0 {
			empty++
		}
		if r.tiles > 64 {
			overflow++
			visible += r.area
			blocked += r.blocked
			overTiles += r.tiles - 64
			if r.result.sum[0].rgb != (matrix.Vec3{}) {
				overRows++
			}
		}
	}
	t.Logf("mask coverage verified for %d rows nonemptyBlocks=%d peak=%d emptyRows=%d overflow=%d litAt12=%d extraBlocks=%d overflowVisible=%d overflowBlocked=%d perRebuildTests=%d perRebuildTraces=%d", len(rows), tiles, peak, empty, overflow, overRows, overTiles, visible, blocked, overflow*6144, visible+blocked)
}

// Use the uploaded position, before the adaptive lift, with canonical
// signed zeros so identical points retain their phase across reallocations.
func cubaturePhase(p matrix.Vec3) uint32 {
	var phase uint32
	for k, m := range [...]uint32{0x9e3779b9, 0x85ebca6b, 0xc2b2ae35} {
		if p[k] != 0 {
			phase ^= math.Float32bits(float32(p[k])) * m
		}
	}
	return phase
}

func cubaturePoolAudit(t *testing.T, rows []balanceRow) {
	// Atomic reservations can have any order. If the total fits every
	// order assigns disjoint ranges and needs no fallback.
	var words, peak, empty, wide, repeated int
	type point struct {
		face int
		p    matrix.Vec3
	}
	seen := make(map[point]int)
	for i, r := range rows {
		words += r.tiles
		peak = max(peak, r.tiles)
		if r.tiles == 0 {
			empty++
		}
		if r.tiles > 64 {
			wide++
		}
		key := point{r.receiver.Face, r.receiver.Position}
		if prev, ok := seen[key]; ok {
			repeated++
			if rows[prev].result != r.result || rows[prev].tiles != r.tiles {
				t.Fatal("equal point changed with row", prev, i)
			}
		}
		seen[key] = i
	}
	capacity := 62*len(rows) - 1
	t.Logf("pool rows=%d repeatedSameFace=%d empty=%d above64=%d peak=%d payload=%d/%d words used=%.4f%% slack=%d bytes", len(rows), repeated, empty, wide, peak, words, capacity, 100*float64(words)/float64(capacity), 4*(capacity-words))
	if words > capacity || peak > 256 {
		t.Fatal("pool overflow")
	}
}

func TestPoolGalleryReference(t *testing.T) {
	z := matrix.Float(math.Copysign(0, -1))
	if cubaturePhase(matrix.Vec3{z, z, z}) != 0 || cubaturePhase(matrix.Vec3{1, 2, 3}) != 0x6ec00000 {
		t.Fatal("invalid phase")
	}
	cubatureGalleryReference(t, true)
}

func TestCubatureGalleryReference(t *testing.T) {
	cubatureGalleryReference(t, false)
}

func cubatureGalleryReference(t *testing.T, pool bool) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_GALLERY_PLACEMENTS")
	if dir == "" || path == "" || matrix.FloatBits != 32 {
		t.Skip("requires public Gallery positions")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var parts []Placement
	if err = json.Unmarshal(raw, &parts); err != nil {
		t.Fatal(err)
	}
	source := visibleParts(t, dir, "gallery")
	if len(parts) != 23 || len(source) != len(parts) {
		t.Fatal("expected original Gallery")
	}
	from, to := make([]int, 276), make([]int, 276)
	for i, p := range parts {
		j := slices.IndexFunc(source, func(q Placement) bool {
			return slices.Equal(p.Positions, q.Positions) && slices.Equal(p.Indices, q.Indices)
		})
		if j < 0 || len(p.Indices) != 36 {
			t.Fatal("unmatched placement", i)
		}
		source[j] = Placement{}
		for k := range 12 {
			from[12*i+k] = 12*j + k
			to[12*j+k] = 12*i + k
		}
	}
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	a, err := BuildPrivatePieceAtlas(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	a.MatchRing()
	if err = a.PrepareFans(parts, l, nil, nil); err != nil {
		t.Fatal(err)
	}
	t.Logf("fresh private=%d fans=%d bands=%d", len(a.Taps), a.nFan, len(a.bands))
	w := newReflectorWorld(t, dir)
	b := newCubatureReplay(t, w, from)
	if pool {
		b.pointPhase = true
		runBalanceGallery(t, dir, w, a, from, to, b, "pool", "hiddenPoolRing16F")
	} else {
		runBalanceGallery(t, dir, w, a, from, to, b, "cubature", "hiddenCubatureRing16F")
	}
}
