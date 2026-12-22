package meshgi

// CoarseSamples appends the fallback layer used by Lookup to the provided
// buffer and returns its independent grid spacing. The regular Samples
// method supplies the fine layer. The Experiment 21 solver has no fallback.
func (s *Solver) CoarseSamples(dst []Sample) ([]Sample, scalar) {
	g := s.graph
	if g == nil {
		return dst, 0
	}
	for i := range g.parents {
		if p := &g.nodes[i]; p.Instance >= 0 {
			dst = append(dst, p.Sample)
		}
	}
	return dst, g.coarse
}
