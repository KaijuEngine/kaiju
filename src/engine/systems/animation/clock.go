package animation

import (
	"cmp"
	"errors"
	"math"
	"slices"
	"sort"
)

// A very short looping clip must not be able to lock up a simulation
// update. Crossing a larger batch fails atomically, before any callbacks.
const MaxCrossings = 65536

type occurrence struct {
	time  float64
	index int
}

type schedule struct {
	start                       []int
	forward, backward           []occurrence
	loop, reverseLoop, pingpong []occurrence
	steps                       []float64
}

// EventSchedule uses the clip cue clock for other time-based content without
// requiring component bindings, transform channels or a particular frame rate.
type EventSchedule struct {
	duration float64
	clock    schedule
}

// NewEventSchedule registers bidirectional events. Simultaneous occurrences
// retain input order, including during reverse playback.
func NewEventSchedule(duration float64, times []float64) (*EventSchedule, error) {
	if !(duration > 0) || math.IsInf(duration, 0) || len(times) > MaxCues {
		return nil, errors.New("invalid event duration or count")
	}
	clip := Clip{Duration: duration, Cues: make([]Cue, len(times))}
	for i, t := range times {
		if !(t >= 0 && t <= duration) {
			return nil, errors.New("event outside duration")
		}
		clip.Cues[i] = Cue{Time: t, Reverse: true}
	}
	s := &EventSchedule{duration: duration}
	s.clock.compile(clip)
	return s, nil
}

// Crossings visits (departure, arrival] in travel order. Loop and pingpong
// accept signed intervals so a player may wrap backwards from zero.
func (s *EventSchedule) Crossings(from, to float64, mode string, visit func(int)) error {
	if visit == nil || math.IsNaN(from) || math.IsNaN(to) || math.IsInf(from, 0) || math.IsInf(to, 0) {
		return errors.New("expected finite event interval and visitor")
	}
	if mode == "once" || mode == "" {
		from, to = max(0, from), max(0, to)
	}
	return s.clock.visit(s.duration, from, to, mode, func(i int, _ float64) { visit(i) })
}

func (s *schedule) compile(c Clip) {
	d := c.Duration
	for _, track := range c.Tracks {
		for i := 1; i < len(track.Keys); i++ {
			if track.Keys[i-1].Interpolation == "step" {
				s.steps = append(s.steps, track.Keys[i].Time)
			}
		}
	}
	slices.Sort(s.steps)
	s.steps = slices.Compact(s.steps)
	for i, q := range c.Cues {
		s.forward = append(s.forward, occurrence{q.Time, i})
		if q.Reverse {
			s.backward = append(s.backward, occurrence{d - q.Time, i})
		}
	}
	// Stable sort preserves authored order for simultaneous events even
	// while playing backwards.
	byTime := func(a, b occurrence) int { return cmp.Compare(a.time, b.time) }
	slices.SortStableFunc(s.forward, byTime)
	slices.SortStableFunc(s.backward, byTime)
	for _, o := range s.forward {
		if o.time == 0 {
			s.start = append(s.start, o.index)
		} else {
			s.pingpong = append(s.pingpong, o)
		}
	}
	for _, o := range s.backward {
		// A turnaround belongs only to the approaching leg.
		if o.time != 0 {
			s.pingpong = append(s.pingpong, occurrence{d + o.time, o.index})
		}
	}
	s.loop = wrapped(s.forward, d)
	s.reverseLoop = wrapped(s.backward, d)
}

// Put zero-time cues at the end of each full cycle, after endpoint cues.
func wrapped(events []occurrence, d float64) []occurrence {
	first := sort.Search(len(events), func(i int) bool { return events[i].time > 0 })
	if first == 0 {
		return events
	}
	out := make([]occurrence, 0, len(events))
	out = append(out, events[first:]...)
	for _, o := range events[:first] {
		out = append(out, occurrence{d, o.index})
	}
	return out
}

// PlaybackTime maps unwrapped, speed-adjusted simulation seconds to the
// clip. For an exact seek, call Sample directly, including at duration.
func (p *Plan) PlaybackTime(elapsed float64, mode string) float64 {
	d := p.clip.Duration
	if !(elapsed > 0) || math.IsInf(elapsed, 0) {
		return 0
	}
	var t float64
	switch mode {
	case "loop":
		t = phase(elapsed, d)
	case "pingpong":
		t = phase(elapsed, 2*d)
		if t > d {
			t = 2*d - t
		}
	default:
		return min(elapsed, d)
	}
	// At elapsed 1.2 a one-second loop gives 0.19999999999999996. A
	// discrete property must change on the same tick as a cue at 0.2.
	steps := p.schedule.steps
	if t != 0 && len(steps) > 0 {
		if i, _ := slices.BinarySearch(steps, t); i < len(steps) && steps[i]-t <= precision(elapsed) {
			return steps[i]
		}
	}
	return t
}

func precision(t float64) float64 {
	t = math.Abs(t)
	return 2 * (t - math.Nextafter(t, 0))
}

func phase(t, period float64) float64 {
	// Decimal periods such as 0.1 may leave a remainder close to an entire
	// period after 0.3 seconds. Snap only within clock precision.
	r := math.Mod(t, period)
	epsilon := precision(t)
	if epsilon < period/2 && (r <= epsilon || period-r <= epsilon) {
		return 0
	}
	return r
}

// StartCues dispatches zero-time cues on a fresh start. Do not call it
// after a pause, seek or loop. The index refers to the original cue list.
func (p *Plan) StartCues(visit func(index int)) {
	for _, i := range p.schedule.start {
		visit(i)
	}
}

// Crossings visits cues in travel order over unwrapped, speed-adjusted
// elapsed seconds. Departure is excluded, arrival included. Decreasing
// elapsed time traverses the same path in reverse. At loop boundaries the
// last frame precedes the first frame. Ping-pong turns fire only on arrival.
func (p *Plan) Crossings(from, to float64, mode string, visit func(index int)) error {
	if visit == nil {
		return errors.New("animation crossing visitor is required")
	}
	return p.VisitCrossings(from, to, mode, func(i int, _ float64) { visit(i) })
}

// VisitCrossings also reports the unwrapped time of each occurrence. A
// player pausing inside a cue must retain the elapsed time, not just the
// clip time, to resume on the same leg of a ping-pong cycle.
func (p *Plan) VisitCrossings(from, to float64, mode string, visit func(index int, elapsed float64)) error {
	if !(from >= 0 && to >= 0) || math.IsInf(from, 0) || math.IsInf(to, 0) {
		return errors.New("animation clock requires finite nonnegative times")
	}
	if visit == nil {
		return errors.New("animation crossing visitor is required")
	}
	return p.schedule.visit(p.clip.Duration, from, to, mode, func(index int, elapsed float64) {
		if mode == "" || mode == "once" {
			elapsed = p.clip.Cues[index].Time
		}
		visit(index, elapsed)
	})
}

func (s *schedule) visit(d, from, to float64, mode string, visit func(int, float64)) error {
	reverse := to < from
	var events []occurrence
	var period float64
	switch mode {
	case "once", "":
		from, to = min(from, d), min(to, d)
		events = s.forward
		if to < from {
			from, to, events = d-from, d-to, s.backward
		}
	case "loop":
		period, events = d, s.loop
		if to < from {
			from, to, events = -from, -to, s.reverseLoop
		}
	case "pingpong":
		period, events = 2*d, s.pingpong
		if to < from {
			// The triangular time mapping is symmetric about elapsed zero.
			from, to = -from, -to
		}
	default:
		return errors.New("animation mode must be once, loop or pingpong")
	}
	if from == to || len(events) == 0 {
		return nil
	}
	// Leave headroom for both sub-frame precision and the signed index
	// calculation (at most 2*MaxCues occurrences per period).
	if period > 0 && max(math.Abs(from), math.Abs(to))/period >= 1<<48 {
		return errors.New("animation elapsed time exceeds clock precision")
	}
	first, last := rank(events, period, from), rank(events, period, to)
	if last-first > MaxCrossings {
		return errors.New("animation cue crossing budget exceeded")
	}
	n := int64(len(events))
	for i := first; i < last; i++ {
		cycle, index := i/n, i%n
		if index < 0 {
			index += n
			cycle--
		}
		o := events[index]
		elapsed := float64(cycle)*period + o.time
		if reverse {
			elapsed = -elapsed
		}
		visit(o.index, elapsed)
	}
	return nil
}

// rank counts occurrences up to and including elapsed time t. Indexing a
// repeated schedule avoids stepping through every loop during a hitch.
func rank(events []occurrence, period, t float64) int64 {
	var cycle float64
	if period > 0 {
		cycle = math.Floor(t / period)
	}
	// Compare in elapsed space to avoid losing a cue such as 0.2 when
	// subtracting its cycle from an elapsed 1.2.
	base := cycle * period
	limit := t
	if period > 0 {
		limit += precision(t)
	}
	i := sort.Search(len(events), func(i int) bool { return base+events[i].time > limit })
	return int64(cycle)*int64(len(events)) + int64(i)
}
