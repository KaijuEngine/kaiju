//go:build debug && editor

package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/rendering"
)

// Statistics share the timestamp slot and its fence. Report drivers without
// either capability separately from the default timestamp-only setting.
func junglePipelineMode(device *rendering.GPUDevice) string {
	if os.Getenv("KAIJU_GPU_STATS") != "1" {
		return "disabled"
	}
	p := &device.PhysicalDevice
	if !p.Features.PipelineStatisticsQuery || p.FindGraphicsFamiliy().TimestampValidBits == 0 ||
		p.Properties.Limits.TimestampPeriod <= 0 {
		return "unsupported"
	}
	return "enabled"
}

// Sum the same distinct, completed frames used by the GPU timing summary.
// Zero-work frames matter here, particularly for incremental shadow updates.
type junglePipelineTotals struct {
	Samples int
	rendering.GPUPipelineStatistics
}

func (t *junglePipelineTotals) add(s rendering.GPUPipelineStatistics) {
	t.Samples++
	t.Supported = true
	t.Queries += s.Queries
	t.Dropped += s.Dropped
	t.EarlySolid = t.EarlySolid.Add(s.EarlySolid)
	t.EarlyMasked = t.EarlyMasked.Add(s.EarlyMasked)
	t.LateSolid = t.LateSolid.Add(s.LateSolid)
	t.LateMasked = t.LateMasked.Add(s.LateMasked)
	t.MaskedDepth = t.MaskedDepth.Add(s.MaskedDepth)
	t.ShadowSolid = t.ShadowSolid.Add(s.ShadowSolid)
	t.ShadowMasked = t.ShadowMasked.Add(s.ShadowMasked)
	for i, c := range s.Cascades {
		t.Cascades[i].Solid = t.Cascades[i].Solid.Add(c.Solid)
		t.Cascades[i].Masked = t.Cascades[i].Masked.Add(c.Masked)
	}
}

// A traversal uses only the three directional passes. A missing or
// incorrectly attributed range must not look like a cheaper cascade.
func checkCascadeStatistics(s *rendering.GPUPipelineStatistics) error {
	if s == nil || !s.Supported || s.Queries == 0 || s.Dropped != 0 {
		return fmt.Errorf("incomplete cascade statistics")
	}
	var solid, masked rendering.GPUInvocationCounts
	for _, c := range s.Cascades {
		solid = solid.Add(c.Solid)
		masked = masked.Add(c.Masked)
	}
	if solid != s.ShadowSolid || masked != s.ShadowMasked {
		return fmt.Errorf("cascade invocations do not match shadow totals")
	}
	return nil
}

// Validate the entire capture, including the transitions trimmed for timing.
// A missing query must never look like a perfectly culled batch.
func checkJunglePipeline(frames []rendering.GPUFrameTiming, idle int, prepass bool) error {
	var shadowVertices uint64
	for i := range frames {
		f := &frames[i]
		s := &f.Statistics
		if !s.Supported || s.Queries == 0 || s.Dropped != 0 || f.Dropped != 0 ||
			f.Sequence == 0 || (i > 0 && f.Sequence != frames[i-1].Sequence+1) {
			return fmt.Errorf("incomplete Jungle pipeline statistics at frame %d: sequence %d, queries %d, dropped %d", i, f.Sequence, s.Queries, s.Dropped)
		}
		solid := s.EarlySolid.Add(s.LateSolid)
		masked := s.EarlyMasked.Add(s.LateMasked)
		if prepass {
			if s.MaskedDepth.Vertex == 0 || s.MaskedDepth.Fragment == 0 {
				return fmt.Errorf("missing Jungle masked depth workload at frame %d", i)
			}
		} else if s.MaskedDepth != (rendering.GPUInvocationCounts{}) {
			return fmt.Errorf("unexpected Jungle masked depth workload at frame %d", i)
		}
		if solid.Vertex == 0 || solid.Fragment == 0 || masked.Vertex == 0 || masked.Fragment == 0 {
			return fmt.Errorf("missing Jungle solid or masked workload at frame %d: %+v", i, s)
		}
		shadow := s.ShadowSolid.Add(s.ShadowMasked)
		if i < idle && shadow != (rendering.GPUInvocationCounts{}) {
			return fmt.Errorf("cached Jungle shadows generated work at idle frame %d: %+v", i, shadow)
		}
		shadowVertices += shadow.Vertex
	}
	if shadowVertices == 0 {
		return fmt.Errorf("no Jungle shadow vertex invocations during camera motion")
	}
	return nil
}
