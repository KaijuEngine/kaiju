//go:build gireference && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"cmp"
	"slices"
	"testing"
)

const conditionalChunk = 32768

type conditionalGroups struct {
	chunks, points, lit, groups, singletons, mixed, fallback, crossing int
}

// One exact, binary segment test per endpoint has already been recorded.
// Give every uniform packet an oracle proof for free and require an
// individual test of each member of a mixed packet. Singleton counts
// are separate, free in the most optimistic estimate.
func (g *conditionalGroups) consume(sorted []uint64, separate bool) {
	if len(sorted) == 0 {
		return
	}
	g.chunks++
	face := func(v uint64) uint64 { return ((v >> 1) - 1) >> 32 }
	for len(sorted) > 0 {
		p := sorted[:min(8, len(sorted))]
		if separate {
			for i, v := range p {
				if face(v) != face(p[0]) {
					p = p[:i]
					break
				}
			}
		}
		visible := 0
		for _, v := range p {
			visible += int(v & 1)
		}
		g.groups++
		g.points += len(p)
		g.lit += visible
		if len(p) == 1 {
			g.singletons++
		}
		if face(p[0]) != face(p[len(p)-1]) {
			g.crossing++
		}
		if visible > 0 && visible < len(p) {
			g.mixed++
			g.fallback += len(p)
		}
		sorted = sorted[len(p):]
	}
}

type conditionalOrdering [2]conditionalGroups

func (o *conditionalOrdering) consume(a []uint64) {
	// Equal Morton codes never use the oracle result as a tie-breaker.
	slices.SortFunc(a, func(a, b uint64) int { return cmp.Compare(a>>1, b>>1) })
	for i := range o {
		o[i].consume(a, i != 0)
	}
}

func (o *conditionalOrdering) report(t *testing.T, tick int, name string, n, lit int) {
	for i, g := range o {
		if g.points != n || g.lit != lit || i == 1 && g.crossing != 0 {
			t.Fatal("lost or crossed endpoint", name, g, n, lit)
		}
		t.Logf("tick=%d order=%s separate=%t chunks=%d groups=%d crossing=%d singles=%d mixed=%d mixedPerPoint=%.6f fallback=%d (%.3f%%) fallbackPlusSingles=%d", tick, name, i != 0, g.chunks, g.groups, g.crossing, g.singletons, g.mixed, float64(g.mixed)/float64(n), g.fallback, 100*float64(g.fallback)/float64(n), g.fallback+g.singletons)
	}
}

func conditionalPacketReport(t *testing.T, tick int, rows []conditionalResult) {
	n, lit := 0, 0
	for _, r := range rows {
		n += r.pool
		lit += r.visible
	}
	if n == 0 || len(rows) != 60 {
		t.Fatal("empty or changed replay", n, len(rows))
	}
	t.Logf("tick=%d rays=%d candidates=%d lit=%d streamBytes[8B descriptors,12B positions,one8BkeyReadWrite]=[%d %d %d] MiB/s60[8B,12B]=[%.2f %.2f]",
		tick, len(rows)*conditionalRays, n, lit, 8*n, 12*n, 16*n, float64(8*n*60)/(1<<20), float64(12*n*60)/(1<<20))
	var pose, receiver, contiguous, interleaved conditionalOrdering
	// The archive and unlimited sorts are only for this offline comparison.
	// In the capped orders each chunk is sorted independently and tails
	// are flushed, never concatenated with the next chunk after sorting.
	all := make([]uint64, 0, n)
	for _, r := range rows {
		for _, v := range r.archive {
			if v != 0 {
				all = append(all, v)
			}
		}
	}
	for chunk := range slices.Chunk(all, conditionalChunk) {
		contiguous.consume(chunk)
	}
	pose.consume(all)
	for i, r := range rows {
		row := all[:0]
		for _, v := range r.archive {
			if v != 0 {
				row = append(row, v)
			}
		}
		var one conditionalOrdering
		one.consume(row)
		for j := range receiver {
			receiver[j].consume(row, j == 1)
		}
		t.Logf("tick=%d stratum=%d n=%d lit=%d mixed=%d fallback=%d separateMixed=%d separateFallback=%d separateSingles=%d", tick, 3+5*i, r.pool, r.visible, one[0].mixed, one[0].fallback, one[1].mixed, one[1].fallback, one[1].singletons)
		if tick == 181 && i == 238/5 && (r.pool != 22990 || r.visible != 43) {
			t.Fatal("lost conditional witness")
		}
	}
	// Interleave before compaction. Walk each original ray ordinal across
	// all 60 receivers, and start a new chunk after 32,768 accepted hits.
	chunk := all[:0]
	for j := range conditionalRays {
		for i := range rows {
			v := rows[i].archive[j]
			if v == 0 {
				continue
			}
			chunk = append(chunk, v)
			if len(chunk) == conditionalChunk {
				interleaved.consume(chunk)
				chunk = chunk[:0]
			}
		}
	}
	interleaved.consume(chunk)
	pose.report(t, tick, "unlimited", n, lit)
	receiver.report(t, tick, "oneReceiver", n, lit)
	contiguous.report(t, tick, "receiverMajor32k", n, lit)
	interleaved.report(t, tick, "rayMajor32k", n, lit)
}

func TestConditionalPacketOracle(t *testing.T) {
	t.Log("8-wide packets sorted by donor face then barycentric Morton. Capped partitions before sort. Independent full-tree shadow tests. No charge for uniform classification, material evaluation, sorting, relighting, scatter, output or receiver hits. Stream prices apply to the 60 receivers only.")
	conditionalReplay(t, false, conditionalPacketReport)
}
