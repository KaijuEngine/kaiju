package rendering

// ShadowCacheCounters aggregates one cascade across views in a timed frame.
// Full, Partial and Cached are mutually exclusive per draw. Other counters
// describe simultaneous input changes or conditions, even on successful reuse.
// Feedback is a cached draw with selector work. Fallback discards the entry.
// Upload and Evictions count potential changes to the cascade's visible cut.
// Residency counts changes to the generation used in the cache key.
type ShadowCacheCounters struct {
	RequestedPages   uint16 `json:",omitempty"`
	HitPages         uint16 `json:",omitempty"`
	RasterPages      uint16 `json:",omitempty"`
	InvalidatedPages uint16 `json:",omitempty"`
	EvictedPages     uint16 `json:",omitempty"`
	Persistent       uint16 `json:",omitempty"`
	DepthExtent      uint16 `json:",omitempty"`
	Coverage         uint16 `json:",omitempty"`
	Full             uint16 `json:",omitempty"`
	Partial          uint16 `json:",omitempty"`
	Cached           uint16 `json:",omitempty"`
	Feedback         uint16 `json:",omitempty"`
	Fallback         uint16 `json:",omitempty"`
	Cold             uint16 `json:",omitempty"`
	LODEye           uint16 `json:",omitempty"`
	XY               uint16 `json:",omitempty"`
	Depth            uint16 `json:",omitempty"`
	Projection       uint16 `json:",omitempty"`
	Membership       uint16 `json:",omitempty"`
	Casters          uint16 `json:",omitempty"`
	Instances        uint16 `json:",omitempty"`
	Bounds           uint16 `json:",omitempty"`
	Evictions        uint16 `json:",omitempty"`
	Residency        uint16 `json:",omitempty"`
	Pending          uint16 `json:",omitempty"`
	Upload           uint16 `json:",omitempty"`
	Config           uint16 `json:",omitempty"`
}

// Observe the original key before the reuse and damage paths modify the entry.
// Use the same fenced slot as the pass timestamps to keep pose attribution exact.
func (g *GPUDevice) observeShadowCache(cascade int, entry *staticShadowEntry, key *staticShadowKey, residency *shadowResidency, ok bool) *ShadowCacheCounters {
	t := g.timing.Load()
	if t == nil || t.active == nil {
		return nil
	}
	c := &t.active.shadowCache[cascade]
	if residency.uploaded {
		c.Upload++
	}
	if residency.evicted {
		c.Evictions++
	}
	if !ok {
		return c
	}
	if key.refining {
		c.Pending++
	}
	old := &entry.key
	if old.view == nil || entry.frame+1 != g.geometry.frame || entry.stable < maxFramesInFlight {
		c.Cold++
		if old.view == nil {
			return c
		}
	}
	if old.projection.eye != key.projection.eye {
		c.LODEye++
	}
	if old.matrix[12] != key.matrix[12] || old.matrix[13] != key.matrix[13] {
		c.XY++
	}
	if old.matrix[14] != key.matrix[14] {
		c.Depth++
	}
	// Separate grid translations from a changed light basis or camera scale.
	m, p := old.matrix, old.projection
	m[12], m[13], m[14] = key.matrix[12], key.matrix[13], key.matrix[14]
	p.eye = key.projection.eye
	if m != key.matrix || p != key.projection {
		c.Projection++
	}
	if old.membership != key.membership {
		c.Membership++
	}
	if old.casters != key.casters {
		c.Casters++
	}
	if old.instances != key.instances {
		c.Instances++
	}
	if old.boundsRevision != key.boundsRevision {
		c.Bounds++
	}
	if old.evictions != key.evictions {
		c.Residency++
	}
	if old.view != key.view || old.revision != key.revision || old.descriptors != key.descriptors ||
		old.layer != key.layer || old.light != key.light || old.settings != key.settings ||
		old.ring != key.ring || old.paged != key.paged {
		c.Config++
	}
	return c
}
