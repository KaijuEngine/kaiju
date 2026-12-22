package meshgi

// Fine regions are 4x4 pages. A coarse region groups 4x4 compatible
// pages of the same instance, side and depth slab. Only measured links
// transfer light. No dense matrix or all-pairs neighbor search is needed.
type flux struct{ before, after scalar }
type region struct {
	key                   address
	next, count           int
	direct, first, second flux
	change                [2]scalar
}
type edge struct {
	to, from      int
	before, after scalar
}

func luminance(v vec) scalar   { return v[0]*.2126 + v[1]*.7152 + v[2]*.0722 }
func (f *flux) add(x flux)     { f.before += x.before; f.after += x.after }
func (f *flux) scale(a scalar) { f.before *= a; f.after *= a }
func (f flux) ratio() scalar {
	d := f.after - f.before
	return max(-1, min(1, d/(f.before+.5*max(0, d)+.00035)))
}
func (s *Solver) parent(k address) int {
	b := int(k.hash() % uint32(len(s.parentIndex)))
	for j := s.parentIndex[b] - 1; j >= 0; j = s.parents[j].next - 1 {
		if s.parents[j].key == k {
			return j
		}
	}
	j := s.stats.Parents
	s.stats.Parents++
	s.parents[j] = region{key: k, next: s.parentIndex[b]}
	s.parentIndex[b] = j + 1
	return j
}

func (s *Solver) project(prev Screen) {
	clear(s.parentIndex)
	clear(s.fine[:s.free])
	clear(s.weights[:s.free])
	s.edges = s.edges[:0]
	for _, id := range s.active {
		pi := id / cells
		p, r := &s.pages[pi], &s.fine[pi]
		if r.count == 0 {
			p.parent = s.parent(p.key.coarse())
		}
		coarse := &s.parents[p.parent]
		f := flux{luminance(s.work[id].previous), luminance(s.tiles[id].Direct)}
		r.direct.add(f)
		coarse.direct.add(f)
		r.count++
		coarse.count++
		s.weights[pi] += scalar(s.work[id].n)
	}
	for i := range s.free {
		r := &s.fine[i]
		if r.count > 0 {
			r.direct.scale(1 / scalar(r.count))
		}
	}
	for i := range s.stats.Parents {
		r := &s.parents[i]
		r.direct.scale(1 / scalar(r.count))
	}
	// Stream the sampled sparse operator once to form the first hop.
	// Negative source indices encode coarse donors beyond two page widths.
	far := s.cfg.Spacing * (side * 2)
	for _, id := range s.active {
		pi := id / cells
		a, t := &s.work[id], &s.tiles[id]
		if a.n == 0 {
			continue
		}
		scale := luminance(t.Albedo) / s.weights[pi]
		for _, q := range s.candidates[a.start : a.start+a.n] {
			if q.path.slot < 0 || !s.valid(q.path) || s.tiles[q.path.slot].touched != s.frame {
				continue
			}
			old := prev.blocks(t.Position, q.path.point)
			if old && q.blocked {
				continue
			}
			j := int(q.path.slot) / cells
			e := edge{pi, j, scale, scale}
			src := s.fine[j].direct
			if q.path.point.Subtract(t.Position).LengthSquared() > far*far {
				j = s.pages[j].parent
				e.from = -1 - j
				src = s.parents[j].direct
				s.stats.FarEdges++
			}
			if old {
				e.before = 0
			}
			if q.blocked {
				e.after = 0
			}
			s.fine[pi].first.add(flux{src.before * e.before, src.after * e.after})
			s.edges = append(s.edges, e)
		}
	}
	s.stats.Edges = len(s.edges)
	for i := range s.free {
		r := &s.fine[i]
		if r.count == 0 {
			continue
		}
		p := &s.parents[s.pages[i].parent]
		f := r.first
		f.scale(scalar(r.count) / scalar(p.count))
		p.first.add(f)
	}
	for _, e := range s.edges {
		var src flux
		if e.from < 0 {
			src = s.parents[-1-e.from].first
		} else {
			src = s.fine[e.from].first
		}
		s.fine[e.to].second.add(flux{src.before * e.before, src.after * e.after})
	}
	for i := range s.free {
		r := &s.fine[i]
		r.change[1] = r.second.ratio()
		r.change[0] = .75*r.first.ratio() + .25*r.change[1]
	}
}
