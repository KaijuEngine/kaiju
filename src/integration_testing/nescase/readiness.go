package nescase

type Readiness struct {
	previous string
	stable   int
}

// Observe requires two unchanged updates after a clean, submitted frame.
func (r *Readiness) Observe(signature string, rendered, resourcesReady bool) bool {
	if !rendered || !resourcesReady || signature != r.previous {
		r.stable = 0
	} else {
		r.stable++
	}
	r.previous = signature
	return rendered && resourcesReady && r.stable >= 2
}
