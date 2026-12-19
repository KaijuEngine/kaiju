package animation

import "sort"

// Velocity returns the analytic derivative in channel units per second.
// At an interior key use the outgoing segment. At the clip's end use the
// incoming segment. Steps have zero slope and may have a value discontinuity.
func (p *Plan) Velocity(track int, time float64) float64 {
	keys := p.clip.Tracks[track].Keys
	if len(keys) < 2 || !(time >= keys[0].Time && time <= keys[len(keys)-1].Time) {
		return 0
	}
	i := sort.Search(len(keys), func(i int) bool { return keys[i].Time > time })
	if i == len(keys) {
		if time != p.clip.Duration {
			return 0
		}
		i--
	}
	a, b := keys[i-1], keys[i]
	dt := b.Time - a.Time
	u := (time - a.Time) / dt
	s := p.curves[track].segments[i-1]
	if a.Interpolation == "inout" {
		return 4 * min(u, 1-u) * s.c / dt
	}
	if a.Interpolation == "cubic" {
		if time == a.Time {
			return a.Out
		}
		if time == b.Time {
			return b.In
		}
	}
	return ((3*s.a*u+2*s.b)*u + s.c) / dt
}
