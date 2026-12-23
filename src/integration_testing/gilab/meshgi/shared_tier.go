package meshgi

// Alternative to either dropping a rejected connection or refining the
// whole surface. Retain an accurate local address only where required.
// For quality studies render requested records on demand, including the
// round trip through 32-bit shared exponent storage.
type sharedTier struct {
	*sharedBrick
	coarse *sharedPage
}

func newSharedTier(w *Scene, s Screen, res int) sharedWorld {
	return &sharedTier{newSharedBrick(w, s, 8).(*sharedBrick), newSharedPage(w, s, res).(*sharedPage)}
}
func (q *sharedTier) Stats() sharedStats {
	v, a := q.sharedBrick.Stats(), q.coarse.Stats()
	v.Bytes += a.Bytes
	v.Sites += a.Sites
	return v
}
func (q *sharedTier) address(h Hit) (id int, site Hit, checks int) {
	id, site = q.coarse.address(h)
	if q.coarse.connected(h, site) {
		return id, site, 1
	}
	id, site = q.p.address(h)
	if !q.p.connected(h, site) {
		return -1, site, 2
	}
	return id + q.coarse.base[len(q.coarse.cuts)], site, 2
}
func (q *sharedTier) Query(h Hit) vec { v, _ := q.QueryCost(h); return v }
func (q *sharedTier) QueryCost(h Hit) (vec, int) {
	id, site, n := q.address(h)
	if id < 0 {
		return vec{}, n
	}
	values, tests := q.fill(site)
	var sum vec
	for i, v := range values {
		sum.AddAssign(sharedUnpack(sharedPack(v)).Scale(q.weights[i]))
	}
	return sum.Multiply(h.Albedo), n + tests
}
