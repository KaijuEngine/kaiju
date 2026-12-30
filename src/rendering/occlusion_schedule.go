package rendering

// OcclusionTotals counts decisions recorded for a view, including those made
// between asynchronous host samples. Probes are a subset of DepthSplits.
type OcclusionTotals struct {
	Frames, DepthSplits, DepthBypasses, DepthProbes uint64
}

func (t *OcclusionTotals) add(stats *StaticInstanceStats) {
	t.Frames++
	t.DepthSplits += uint64(stats.DepthSplits)
	t.DepthBypasses += uint64(stats.DepthBypasses)
	t.DepthProbes += uint64(stats.DepthProbes)
}

func (t OcclusionTotals) Since(start OcclusionTotals) OcclusionTotals {
	t.Frames -= start.Frames
	t.DepthSplits -= start.DepthSplits
	t.DepthBypasses -= start.DepthBypasses
	t.DepthProbes -= start.DepthProbes
	return t
}

func (v *RenderView) OcclusionTotals() OcclusionTotals {
	v.mutex.RLock()
	defer v.mutex.RUnlock()
	return v.geometry.occlusion
}

// Keep a schedule across camera motion and temporal jitter. The adaptive
// main-camera and Stage root paths are mutually exclusive. A history reset marks
// a discontinuity. Re-evaluate the new view before skipping any depth work
// and ignore feedback still in flight from the previous shot.
type occlusionSchedule struct {
	view          *RenderView
	mask          RenderLayerMask
	width, height int
	revision      uint64
	poor          int
	cooling       bool
	skip          int
}

const (
	poorSamples = 3
	probeDelay  = 30
)

func (s *occlusionSchedule) matches(k depthKey) bool {
	return s.view == k.view && s.mask == k.mask && s.width == k.width && s.height == k.height && s.revision == k.revision
}

func (s *occlusionSchedule) bypass(k depthKey) bool {
	if !s.matches(k) {
		*s = occlusionSchedule{view: k.view, mask: k.mask, width: k.width, height: k.height, revision: k.revision}
	}
	if s.skip == 0 {
		return false
	}
	s.skip--
	return true
}

// A split already copies the GPU's counters into coherent storage. Remember
// just the late streams for this slot, excluding occluders, casters, ordinary
// draws and groups rejected by the depth path's compatibility checks.
type occlusionFeedback struct {
	streams []*staticInstanceFrame
	roots   []geometryCount
	probe   bool
}

func (p *gpuDepthPyramid) trackSplit(f *depthFrame, late []*staticInstanceFrame, stats *StaticInstanceStats) {
	stats.DepthSplits++
	if !p.adaptive {
		return
	}
	f.feedback.streams = append(f.feedback.streams[:0], late...)
	p.schedule.track(f, stats)
}

func (s *occlusionSchedule) track(f *depthFrame, stats *StaticInstanceStats) {
	f.feedback.probe = s.cooling
	if f.feedback.probe {
		stats.DepthProbes++
		s.skip = probeDelay
	}
}

// Read only after this slot's fence, before the next stream update or resize.
// A probe uses the same fresh depth as any split. On bypass the regular
// frustum/LOD path re-compacts once because staticInstanceKey.late changes.
func (s *occlusionSchedule) consume(f *depthFrame) {
	feedback := &f.feedback
	if len(feedback.streams) == 0 {
		return
	}
	streams := feedback.streams
	feedback.streams = streams[:0]
	defer clear(streams)
	// Older splits may still be in flight when the schedule enters cooldown.
	if !f.submitted || !s.matches(f.key) || feedback.probe != s.cooling {
		return
	}
	var visible, rejected uint64
	for _, stream := range streams {
		b := &stream.batch
		if b.Words == nil { // destroyed and unmapped before the slot returned
			return
		}
		visible += uint64(b.Words[b.CommandOffset(0)+1])
		rejected += uint64(b.Words[b.RejectionOffset(0)])
	}
	s.observe(visible+rejected, rejected)
}

func (s *occlusionSchedule) observe(total, rejected uint64) {
	// Use the aggregate post-frustum, post-LOD rejection fraction as a
	// proxy for savings. Empty cuts are unprofitable. Hysteresis keeps a
	// workload near the 10% threshold from bouncing between paths.
	if s.cooling {
		if total != 0 && rejected*5 >= total {
			s.cooling, s.skip = false, 0
		}
		return
	}
	if total != 0 && rejected*10 >= total {
		s.poor = 0
		return
	}
	s.poor++
	if s.poor == poorSamples {
		s.poor, s.cooling, s.skip = 0, true, probeDelay
	}
}
