package style

import (
	"cmp"
	"slices"
)

// KeyPoints with empty Values take the property's underlying computed value.
type KeyPoint struct {
	Offset       float64
	Values       Values
	Ease         Easing
	HasEase      bool
	Composite    Composite
	HasComposite bool
}
type KeyTrack struct {
	Property string
	Points   []KeyPoint
}

// CompileTracks folds declarations independently at each offset, including
// shorthands and segment easing authored in separate blocks at the same offset.
func (k *Keyframes) CompileTracks() []KeyTrack {
	blocks := map[float64][]Rule{}
	var offsets []float64
	for _, frame := range k.Frames {
		for _, o := range frame.Offsets {
			if _, ok := blocks[o]; !ok {
				offsets = append(offsets, o)
			}
			blocks[o] = append(blocks[o], frame.Rules...)
		}
	}
	slices.Sort(offsets)
	var tracks []KeyTrack
	indices := map[string]int{}
	easings := map[float64]Easing{}
	compositions := map[float64]Composite{}
	for _, o := range offsets {
		var rules []Rule
		for _, r := range blocks[o] {
			if !r.Important && !r.Invalid {
				rules = append(rules, r)
			}
		}
		for _, r := range ComputeLonghands(rules) {
			if r.Property == "animation-timing-function" && len(r.Values) == 1 {
				if e, ok := timing(r.Values[0]); ok {
					easings[o] = e
				}
				continue
			}
			if r.Property == "animation-composition" && len(r.Values) == 1 {
				if c, ok := ParseComposite(r.Values[0]); ok {
					compositions[o] = c
				}
				continue
			}
			if IsMotionControl(r.Property) {
				continue
			}
			i, ok := indices[r.Property]
			if !ok {
				i = len(tracks)
				indices[r.Property] = i
				tracks = append(tracks, KeyTrack{Property: r.Property})
			}
			tracks[i].Points = append(tracks[i].Points, KeyPoint{Offset: o, Values: r.Values})
		}
	}
	for i := range tracks {
		p := tracks[i].Points
		if p[0].Offset > 0 {
			p = append([]KeyPoint{{}}, p...)
		}
		if p[len(p)-1].Offset < 1 {
			p = append(p, KeyPoint{Offset: 1})
		}
		for j := range p {
			p[j].Ease, p[j].HasEase = easings[p[j].Offset]
			p[j].Composite, p[j].HasComposite = compositions[p[j].Offset]
		}
		tracks[i].Points = p
	}
	slices.SortFunc(tracks, func(a, b KeyTrack) int { return cmp.Compare(a.Property, b.Property) })
	return tracks
}
