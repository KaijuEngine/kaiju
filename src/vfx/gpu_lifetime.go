package vfx

import "kaijuengine.com/matrix"

// Split the lifetime interval into one stratum per accepted birth. Each
// tick gets a seeded offset inside its strata. Longest lives come first,
// independently of the per-serial spatial random stream. Each tick thus
// has one surviving prefix, even across bursts and interrupted playback.
// See vfx_variable.glsl for the corresponding per-particle duration.
func (g *GPUStream) retireVariable() {
	p := g.Plan
	span := p.Lifetime - p.MinLifetime
	for age := max(1, int(matrix.Ceil(p.MinLifetime))); age < g.used; age++ {
		i := g.next - age
		if i < 0 {
			i += len(g.history)
		}
		t := &g.history[i]
		if t.Count == 0 {
			continue
		}
		// The following tick's serial gives the original birth count even
		// after deaths, including a rollover of the low serial word.
		end := uint32(g.NextSerial)
		if age != 1 {
			end = g.history[(i+1)%len(g.history)].First
		}
		n := matrix.Float(end - t.First)
		phase := matrix.Float(noiseHash(t.First^g.Seed^0xd1b54a35)>>8) * (1.0 / (1 << 24))
		// Search the surviving prefix. Bound the work even when many
		// lifetimes round to exactly the same tick near a narrow interval.
		a := matrix.Float(age)
		keep, hi := uint32(0), t.Count
		for keep < hi {
			mid := (keep + hi) / 2
			if p.Lifetime-span*((matrix.Float(mid)+phase)/n) > a {
				keep = mid + 1
			} else {
				hi = mid
			}
		}
		g.Live -= int(t.Count - keep)
		t.Count = keep
	}
}
