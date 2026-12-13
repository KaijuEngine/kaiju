package rendering

// ShadowTotals counts recorded work across a view's lifetime. A host sampling
// GeometryStats during asynchronous rendering could miss a one-frame scroll.
type ShadowTotals struct {
	Frames                                         uint64
	CachedCascades, ScrolledCascades, FullCascades uint64
	DiagonalCascades, LocalCascades                uint64 // diagonals are included in ScrolledCascades
	RingCascades, ShadowPatches                    uint64 // copy-free partial updates and all partial render areas
	ShadowPagesUpdated, ShadowPagesReused          uint64
	ShadowStaticDispatches                         uint64
	// Static caster counts arrive on frame-slot reuse. ShadowFeedbackFrame in
	// GeometryStats identifies the source frame of the latest contribution.
	ShadowStripCandidates, ShadowStripVisible uint64
	ShadowFullCandidates, ShadowFullVisible   uint64
}

func (t *ShadowTotals) add(s *GeometryStats) {
	t.Frames++
	t.CachedCascades += uint64(s.CachedCascades)
	t.ScrolledCascades += uint64(s.ScrolledCascades)
	t.DiagonalCascades += uint64(s.DiagonalCascades)
	t.LocalCascades += uint64(s.LocalCascades)
	t.RingCascades += uint64(s.RingCascades)
	t.ShadowPatches += uint64(s.ShadowPatches)
	t.FullCascades += uint64(s.FullCascades)
	t.ShadowPagesUpdated += uint64(s.ShadowPagesUpdated)
	t.ShadowPagesReused += uint64(s.ShadowPagesReused)
	t.ShadowStaticDispatches += uint64(s.ShadowStaticDispatches)
	t.ShadowStripCandidates += uint64(s.ShadowStripCandidates)
	t.ShadowStripVisible += uint64(s.ShadowStripVisible)
	t.ShadowFullCandidates += uint64(s.ShadowFullCandidates)
	t.ShadowFullVisible += uint64(s.ShadowFullVisible)
}

// Since returns the work recorded since an earlier snapshot of the same view.
func (t ShadowTotals) Since(start ShadowTotals) ShadowTotals {
	t.Frames -= start.Frames
	t.CachedCascades -= start.CachedCascades
	t.ScrolledCascades -= start.ScrolledCascades
	t.DiagonalCascades -= start.DiagonalCascades
	t.LocalCascades -= start.LocalCascades
	t.RingCascades -= start.RingCascades
	t.ShadowPatches -= start.ShadowPatches
	t.FullCascades -= start.FullCascades
	t.ShadowPagesUpdated -= start.ShadowPagesUpdated
	t.ShadowPagesReused -= start.ShadowPagesReused
	t.ShadowStaticDispatches -= start.ShadowStaticDispatches
	t.ShadowStripCandidates -= start.ShadowStripCandidates
	t.ShadowStripVisible -= start.ShadowStripVisible
	t.ShadowFullCandidates -= start.ShadowFullCandidates
	t.ShadowFullVisible -= start.ShadowFullVisible
	return t
}

func (v *RenderView) ShadowTotals() ShadowTotals {
	v.mutex.RLock()
	defer v.mutex.RUnlock()
	return v.geometry.shadows
}
