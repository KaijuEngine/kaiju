package main

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
)

type band struct {
	Prototype            int
	Name                 string
	Section, Band        int
	MinPixels, MaxPixels float64
}

type drawSample struct {
	band
	counts
	Pose                                                 int
	Triangles, Placements, Vertices, Sampled             uint64
	ClippedAway, UnderQuarterPixel, UnderPixel, NoCenter uint64
}

type estimates struct{ clipped, quarter, pixel, noCenter float64 }
type bandTotal struct {
	counts
	estimates
	sampled, placements, vertices uint64
}

// Each draw uses its own stratified sample cap. Pooling raw sample counts
// before weighting would understate the largest sections.
func (r drawSample) estimate() (estimates, error) {
	n := r.Sampled
	if n == 0 || n > r.Triangles || r.Triangles != r.InputPrimitives || r.ClippedAway > n ||
		r.UnderQuarterPixel > r.UnderPixel || r.UnderPixel > n-r.ClippedAway || r.NoCenter > n-r.ClippedAway {
		return estimates{}, fmt.Errorf("invalid coverage at pose %d, prototype %d", r.Pose, r.Prototype)
	}
	weight := func(v uint64) float64 { return float64(r.Triangles) * float64(v) / float64(n) }
	return estimates{weight(r.ClippedAway), weight(r.UnderQuarterPixel), weight(r.UnderPixel), weight(r.NoCenter)}, nil
}

func attribution(rows []drawSample, frames []frame) (map[band]*bandTotal, []counts, error) {
	totals := make(map[band]*bandTotal)
	byPose := make([]counts, len(frames))
	for _, r := range rows {
		if r.Pose < 0 || r.Pose >= len(frames) {
			return nil, nil, fmt.Errorf("invalid geometry pose %d", r.Pose)
		}
		e, err := r.estimate()
		if err != nil {
			return nil, nil, err
		}
		byPose[r.Pose] = byPose[r.Pose].Add(r.counts)
		t := totals[r.band]
		if t == nil {
			t = new(bandTotal)
			totals[r.band] = t
		}
		t.counts = t.counts.Add(r.counts)
		t.clipped += e.clipped
		t.quarter += e.quarter
		t.pixel += e.pixel
		t.noCenter += e.noCenter
		t.sampled += r.Sampled
		t.placements += r.Placements
		t.vertices += r.Vertices
	}
	// Non-paged masked draws have hardware counts but no selected IDs.
	residuals := make([]counts, len(frames))
	for i, c := range byPose {
		total := maskedCamera(frames[i].GPU.Statistics)
		if c.InputPrimitives == 0 || c.InputPrimitives > total.InputPrimitives || c.Vertex > total.Vertex ||
			c.Clipping > total.Clipping || c.Fragment > total.Fragment {
			return nil, nil, fmt.Errorf("inconsistent geometry at pose %d", i)
		}
		rem := counts{InputPrimitives: total.InputPrimitives - c.InputPrimitives, Vertex: total.Vertex - c.Vertex,
			Clipping: total.Clipping - c.Clipping, Fragment: total.Fragment - c.Fragment}
		if rem.InputPrimitives == 0 && rem != (counts{}) {
			return nil, nil, fmt.Errorf("unattributed invocations without primitives at pose %d", i)
		}
		residuals[i] = rem
	}
	return totals, residuals, nil
}

func appendAttribution(name string, rows []drawSample, frames []frame, bands, other *table) error {
	totals, residuals, err := attribution(rows, frames)
	if err != nil {
		return err
	}
	keys := slices.SortedFunc(maps.Keys(totals), func(a, b band) int {
		return cmp.Or(cmp.Compare(a.Prototype, b.Prototype), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Section, b.Section),
			cmp.Compare(a.Band, b.Band), cmp.Compare(a.MinPixels, b.MinPixels), cmp.Compare(a.MaxPixels, b.MaxPixels))
	})
	for _, k := range keys {
		t := totals[k]
		bands.add(name, k.Prototype, k.Name, k.Section, k.Band, k.MinPixels, k.MaxPixels,
			t.InputPrimitives, t.Vertex, t.Clipping, t.Fragment, t.clipped, t.quarter, t.pixel, t.noCenter, t.sampled, t.placements, t.vertices)
	}
	for i, c := range residuals {
		other.add(name, i, c.InputPrimitives, c.Vertex, c.Clipping, c.Fragment)
	}
	return nil
}
