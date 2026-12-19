package animationdoc

import "sort"

// AdjacentKey finds the first strictly earlier or later key, across all
// channels for track -1. A coincident pose counts as a single stop.
func (d *Document) AdjacentKey(at float64, track int, forward bool) (float64, bool) {
	tracks := d.Clip().Tracks
	if track != -1 {
		if track < 0 || track >= len(tracks) {
			return at, false
		}
		tracks = tracks[track : track+1]
	}
	best, found := at, false
	for _, tr := range tracks {
		keys := tr.Keys
		if forward {
			i := sort.Search(len(keys), func(i int) bool {
				return keys[i].Time > at && !same(keys[i].Time, at)
			})
			if i < len(keys) && (!found || keys[i].Time < best) {
				best, found = keys[i].Time, true
			}
		} else {
			i := sort.Search(len(keys), func(i int) bool {
				return keys[i].Time >= at || same(keys[i].Time, at)
			})
			if i > 0 && (!found || keys[i-1].Time > best) {
				best, found = keys[i-1].Time, true
			}
		}
	}
	return best, found
}
