package animationdoc

import (
	"maps"
	"slices"
)

// MissingTargets lists unresolved named slots in deterministic order.
// The player is implicit. Muted channels do not affect the preview, and
// cues only run in Play, so report their slots separately from blockers.
func (d *Document) MissingTargets(links map[string]string) (tracks, all []string) {
	missing := make(map[string]struct{})
	for i, t := range d.Clip().Tracks {
		if t.Target != "" && links[t.Target] == "" && d.Enabled(i) {
			missing[t.Target] = struct{}{}
		}
	}
	tracks = slices.Sorted(maps.Keys(missing))
	for _, q := range d.Clip().Cues {
		if q.Target != "" && links[q.Target] == "" {
			missing[q.Target] = struct{}{}
		}
	}
	return tracks, slices.Sorted(maps.Keys(missing))
}
