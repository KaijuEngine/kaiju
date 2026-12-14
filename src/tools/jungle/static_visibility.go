package jungle

import (
	"fmt"
	"runtime"
	"time"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/rendering/scene_visibility"
)

type StaticReport struct {
	BuildMS                   float64
	IndexBytes, ViewBytes     uint64
	First                     StaticResult
	PeakRanges, VerifiedPoses int
	Idle, Dolly               Measurement
}

type StaticResult struct {
	Batches, Ranges, Visible int
	Triangles                int64
}

// StaticIndex reads the full placement table twice without expanding source
// geometry. The placement ID is the index of the 52-byte record on disk.
func (idx *Index) StaticIndex(s *Scene) (*scene_visibility.Index, error) {
	return scene_visibility.BuildFrom(len(idx.objects), func(i int) scene_visibility.Placement {
		o := &idx.objects[i]
		return scene_visibility.Placement{Center: o.center, Extent: o.extent, Prototype: o.mesh, Disabled: s.Meshes[o.mesh].Triangles == 0}
	})
}

func (s *Scene) staticCounts(r scene_visibility.Result) StaticResult {
	out := StaticResult{Batches: len(r.Batches), Ranges: len(r.Ranges)}
	for _, b := range r.Batches {
		out.Visible += int(b.Count)
		out.Triangles += int64(b.Count) * int64(s.Meshes[b.Prototype].Triangles)
	}
	return out
}

// verifyIDs runs outside the timed loop. Mark every brute-force survivor and
// clear each bit exactly once while expanding the returned ranges.
func (idx *Index) verifyIDs(s *Scene, f geometry.Frustum, ids []uint32, r scene_visibility.Result, expected []uint64) error {
	clear(expected)
	remaining := 0
	for _, o := range idx.objects {
		box := geometry.NewAABB(o.center, o.extent)
		if s.Meshes[o.mesh].Triangles > 0 && box.IntersectsFrustum(f) {
			expected[o.placement/64] |= uint64(1) << (o.placement % 64)
			remaining++
		}
	}
	at := 0
	for i, b := range r.Batches {
		if b.RangeCount == 0 || int(b.FirstRange) != at || at+int(b.RangeCount) > len(r.Ranges) || (i > 0 && r.Batches[i-1].Prototype >= b.Prototype) {
			return fmt.Errorf("invalid prototype batch %+v", b)
		}
		count := 0
		for _, span := range r.Ranges[at : at+int(b.RangeCount)] {
			if span.Count == 0 || uint64(span.First)+uint64(span.Count) > uint64(len(ids)) {
				return fmt.Errorf("invalid span %+v", span)
			}
			for _, id := range ids[span.First : span.First+span.Count] {
				bit := uint64(1) << (id % 64)
				if int(id) >= len(idx.objects) || expected[id/64]&bit == 0 || idx.objects[id].mesh != b.Prototype {
					return fmt.Errorf("unexpected, repeated or misgrouped placement %d for prototype %d", id, b.Prototype)
				}
				expected[id/64] &^= bit
				remaining--
				count++
			}
		}
		if count != int(b.Count) {
			return fmt.Errorf("batch count %d, expected %d", count, b.Count)
		}
		at += int(b.RangeCount)
	}
	if remaining != 0 || at != len(r.Ranges) {
		return fmt.Errorf("missing %d placements, %d unused ranges", remaining, len(r.Ranges)-at)
	}
	return nil
}

// BenchmarkStatic compares reusable batched output to the cell visibility
// baseline at every pose, with separate exact ID verification.
func (idx *Index) BenchmarkStatic(s *Scene, expected []Visibility, loops int, verifyAll bool) (StaticReport, error) {
	var report StaticReport
	if len(expected) != len(s.Camera.Path) || len(expected) == 0 || loops <= 0 {
		return report, fmt.Errorf("invalid reference visibility or loop count")
	}
	start := time.Now()
	index, err := idx.StaticIndex(s)
	if err != nil {
		return report, err
	}
	view := index.NewView()
	report.BuildMS = float64(time.Since(start)) / 1e6
	report.IndexBytes, report.ViewBytes = index.StorageBytes(), view.StorageBytes()
	set := make([]uint64, (len(idx.objects)+63)/64)
	step := max(1, len(expected)/4)
	if verifyAll {
		step = 1
	}
	for i := 0; i < len(expected); i += step {
		f := s.Camera.Frustum(i)
		r := view.Cull(f)
		if err = idx.verifyIDs(s, f, index.PlacementIDs(), r, set); err != nil {
			return report, fmt.Errorf("static visibility pose %d: %w", i, err)
		}
		report.VerifiedPoses++
		if i == 0 {
			report.First = s.staticCounts(r)
		}
	}
	for pass, target := range []*Measurement{&report.Idle, &report.Dolly} {
		samples := make([]time.Duration, len(expected)*loops)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		for i := range samples {
			start := time.Now()
			frame := i * pass % len(expected)
			got := s.staticCounts(view.Cull(s.Camera.Frustum(frame)))
			samples[i] = time.Since(start)
			ref := expected[frame]
			if got.Visible != ref.Visible || got.Triangles != ref.Triangles {
				return report, fmt.Errorf("static visibility pose %d: %+v vs %+v", frame, got, ref)
			}
			report.PeakRanges = max(report.PeakRanges, got.Ranges)
		}
		runtime.ReadMemStats(&after)
		*target = Summarize(samples, before, after)
	}
	return report, nil
}
