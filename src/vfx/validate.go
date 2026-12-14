package vfx

import (
	"maps"
	"slices"

	"kaijuengine.com/matrix"
)

// Report describes a checked source without reserving a player. Asset IDs
// include those in unused recipes, even if all instances override them.
type Report struct {
	Parameters     []Parameter   `json:"parameters,omitempty"`
	Name           string        `json:"name"`
	Capacity       int           `json:"capacity"`
	Layers         []LayerBudget `json:"layers"`
	Textures       []string      `json:"textures,omitempty"`
	Meshes         []string      `json:"meshes,omitempty"`
	RenderCapacity int           `json:"renderCapacity"`
}

// Peak covers scheduled births at maximum lifetime. Distance and event
// births depend on gameplay and are reported separately.
type LayerBudget struct {
	Group           string       `json:"group,omitempty"`
	Locked          bool         `json:"locked,omitempty"`
	Name            string       `json:"name"`
	QualityPriority string       `json:"qualityPriority"`
	Capacity        int          `json:"capacity"`
	Peak            uint64       `json:"peak"`
	RatePerUnit     matrix.Float `json:"ratePerUnit,omitempty"`
	EventBudget     int          `json:"eventBudget,omitempty"`
}

// Validate uses the same compiler as Parse. No host, GPU or filesystem is
// required. Only project texture and mesh IDs need resolving by the caller.
func Validate(data []byte) (Report, error) {
	s, p, err := compileSource(data)
	if err != nil {
		return Report{}, err
	}
	textures := make(map[string]struct{})
	meshes := make(map[string]struct{})
	collect := func(a Appearance) {
		textures[a.Texture] = struct{}{}
		textures[a.Cinematic.Normal] = struct{}{}
		textures[a.Cinematic.Positive] = struct{}{}
		textures[a.Cinematic.Negative] = struct{}{}
		meshes[a.Mesh] = struct{}{}
	}
	for _, r := range s.Recipes {
		collect(r.Appearance)
	}
	report := Report{Name: p.name, Capacity: p.capacity, Layers: make([]LayerBudget, len(p.layers)), Parameters: p.Parameters()}
	for i := range p.layers {
		l := &p.layers[i]
		report.Layers[i] = LayerBudget{Name: l.name, Capacity: l.capacity, Peak: l.peak(),
			Group: s.Effect.Layers[i].Group, Locked: s.Effect.Layers[i].Locked,
			QualityPriority: l.qualityPriority, RatePerUnit: s.Effect.Layers[i].RatePerUnit}
		if l.events != nil {
			report.Layers[i].EventBudget = l.events.budget
		}
		collect(s.Effect.Layers[i].Appearance)
	}
	report.RenderCapacity = p.RenderCapacity()
	delete(meshes, "")
	report.Meshes = slices.Sorted(maps.Keys(meshes))
	delete(textures, "")
	for id := range textures {
		if _, ok := BuiltinTexture(id); ok {
			delete(textures, id)
		}
	}
	report.Textures = slices.Sorted(maps.Keys(textures))
	return report, nil
}

// Bound continuous births and find the densest lifetime-sized burst window
// in O(number of bursts), including bursts that overlap across a loop seam.
func (l *layerPlan) peak() uint64 {
	e := &l.emission
	window := uint64(matrix.Ceil(l.lifetime[1] * tickRate))
	if !e.loop && e.duration > 0 {
		window = min(window, e.duration)
	}
	total := uint64(matrix.Ceil(float64(window) * l.peakRate() / tickRate))
	n := len(e.bursts)
	if n == 0 {
		return total
	}
	if e.loop {
		// Every full cycle contributes the same count. For the remainder
		// visit a second cycle so the window can straddle the boundary.
		cycles := window / e.duration
		for _, burst := range e.bursts {
			total += cycles * uint64(burst.count)
		}
		window %= e.duration
		if window == 0 {
			return total
		}
		n *= 2
	}
	burstAt := func(i int) burstPlan {
		if i < len(e.bursts) {
			return e.bursts[i]
		}
		b := e.bursts[i-len(e.bursts)]
		b.tick += e.duration
		return b
	}
	var sum, peak uint64
	left := 0
	for right := range n {
		last := burstAt(right)
		sum += uint64(last.count)
		for first := burstAt(left); last.tick-first.tick >= window; first = burstAt(left) {
			sum -= uint64(first.count)
			left++
		}
		peak = max(peak, sum)
	}
	return total + peak
}
