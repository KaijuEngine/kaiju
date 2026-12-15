//go:build debug && editor

package integration_testing

import (
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/tools/jungle"
)

type jungleTraversalFrame struct {
	Pose              int
	WallMS, RestageMS float64
	Restaged          bool
	Staged            int
	Streaming         rendering.GeometryStreamingStats
	Placements        rendering.StaticPageStats
	RayTracing        *rendering.RayTracingStats `json:",omitempty"`
	GPU               junglePoseTiming
}

type jungleTraversalSummary struct {
	Name                                         string
	Start, End, Frames                           int
	WallMedianMS, WallP95MS, WallMaxMS           float64
	GPUMedianMS, GPUP95MS, GPUMaxMS              float64
	Restages                                     int
	RestageMS                                    float64
	PeakStaged, PeakPoolBytes, PeakResidentPages int
	UploadedBytes                                int64
	UploadedPages, EvictedPages, FlushedPages    int
}

// Keep cuts, cold frames and restaging spikes in the sample. RestageMS is a
// component of host wall time and must not be added to it a second time.
func summarizeTraversal(frames []jungleTraversalFrame, legs []jungle.TraversalLeg, poolMiB, uploadMiB int, requireEvictions bool) ([]jungleTraversalSummary, error) {
	if len(frames) == 0 || poolMiB < 1 || poolMiB > 1024 || uploadMiB < 1 || uploadMiB > poolMiB {
		return nil, fmt.Errorf("invalid traversal with %d frames, %d MiB pool and %d MiB upload budget", len(frames), poolMiB, uploadMiB)
	}
	validMS := func(v float64) bool { return v > 0 && !matrix.IsInf(v, 0) }
	resident, evicted := 0, 0
	var uploaded int64
	for i := range frames {
		f := &frames[i]
		s := f.Streaming
		if f.Placements.UploadedBytes > rendering.StaticPageUploadBudget || f.Placements.UploadedBytes < 0 {
			return nil, fmt.Errorf("static placement upload exceeded budget at pose %d: %+v", i, f.Placements)
		}
		if f.Pose != i || f.GPU.Pose != i || s.Frame == 0 || (i > 0 && s.Frame != frames[i-1].Streaming.Frame+1) {
			return nil, fmt.Errorf("incomplete traversal capture at pose %d (host %d, GPU %d, streaming frame %d)", i, f.Pose, f.GPU.Pose, s.Frame)
		}
		if !validMS(f.WallMS) || !validMS(f.GPU.GPUMS) || (f.RestageMS != 0 && !validMS(f.RestageMS)) || f.Staged < 0 {
			return nil, fmt.Errorf("invalid traversal timing or staging count at pose %d", i)
		}
		if s.Flushed != (i == 0) || (i > 0 && s.FlushedPages != 0) {
			return nil, fmt.Errorf("expected one cold detail flush at pose 0, got %+v at pose %d", s, i)
		}
		if i == 0 && (s.ResidentPages != 0 || s.UploadedPages != 0) {
			return nil, fmt.Errorf("stale detail survived the cold start: %+v", s)
		}
		if s.PoolBytes > poolMiB<<20 || s.UploadedBytes > uploadMiB<<20 || s.UploadedBytes > s.PoolBytes {
			return nil, fmt.Errorf("geometry streaming exceeded budget at pose %d: %+v", i, s)
		}
		// Count detached storage separately. It can only decrease, and
		// the active pool cannot grow before retirement completes.
		if s.RetiringBytes < 0 || (s.RetiringBytes != 0 && i > 0 &&
			(s.RetiringBytes > frames[i-1].Streaming.RetiringBytes || s.PoolBytes > frames[i-1].Streaming.PoolBytes)) {
			return nil, fmt.Errorf("invalid pool retirement at pose %d: %+v", i, s)
		}
		// The cold flush discards pre-run detail. Only in-run pressure
		// evictions count toward the stress test.
		if min(s.UploadedBytes, s.UploadedPages, s.EvictedPages, s.FlushedPages, s.ResidentPages) < 0 ||
			(s.UploadedBytes == 0) != (s.UploadedPages == 0) || s.EvictedPages > resident ||
			s.ResidentPages != resident-s.EvictedPages+s.UploadedPages {
			return nil, fmt.Errorf("inconsistent detail page counters at pose %d: %+v after %d resident pages", i, s, resident)
		}
		resident = s.ResidentPages
		uploaded += int64(s.UploadedBytes)
		evicted += s.EvictedPages
	}
	if requireEvictions && (uploaded == 0 || evicted == 0) {
		return nil, fmt.Errorf("traversal did not exercise geometry pressure: %d bytes uploaded, %d pages evicted", uploaded, evicted)
	}

	// Same nearest ranks as the Jungle dolly, with no endpoint trimming.
	times := func(samples []float64) (median, p95, maximum float64) {
		slices.Sort(samples)
		n := len(samples)
		return samples[(n-1)/2], samples[(95*n-1)/100], samples[n-1]
	}
	out := make([]jungleTraversalSummary, len(legs))
	next := 0
	for i, leg := range legs {
		if leg.Name == "" || leg.Start != next || leg.End <= leg.Start || leg.End > len(frames) {
			return nil, fmt.Errorf("invalid traversal leg %+v at pose %d", leg, next)
		}
		next = leg.End
		r := &out[i]
		r.Name, r.Start, r.End, r.Frames = leg.Name, leg.Start, leg.End, leg.End-leg.Start
		wall, gpu := make([]float64, r.Frames), make([]float64, r.Frames)
		for j := range r.Frames {
			f := &frames[leg.Start+j]
			wall[j], gpu[j] = f.WallMS, f.GPU.GPUMS
			if f.Restaged {
				r.Restages++
			}
			r.RestageMS += f.RestageMS
			r.PeakStaged = max(r.PeakStaged, f.Staged)
			s := f.Streaming
			r.PeakPoolBytes = max(r.PeakPoolBytes, s.PoolBytes)
			r.PeakResidentPages = max(r.PeakResidentPages, s.ResidentPages)
			r.UploadedBytes += int64(s.UploadedBytes)
			r.UploadedPages += s.UploadedPages
			r.EvictedPages += s.EvictedPages
			r.FlushedPages += s.FlushedPages
		}
		r.WallMedianMS, r.WallP95MS, r.WallMaxMS = times(wall)
		r.GPUMedianMS, r.GPUP95MS, r.GPUMaxMS = times(gpu)
	}
	if next != len(frames) {
		return nil, fmt.Errorf("traversal legs cover %d of %d poses", next, len(frames))
	}
	return out, nil
}
