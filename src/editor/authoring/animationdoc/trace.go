package animationdoc

import "errors"

// CueOccurrence keeps the original cue index and resolved clip time, even
// when the same cue appears repeatedly at different elapsed times.
type CueOccurrence struct {
	Index     int     `json:"index"`
	Elapsed   float64 `json:"elapsed"`
	Time      float64 `json:"time"`
	Event     string  `json:"event"`
	Component string  `json:"component"`
	Target    string  `json:"target"`
}

type CueTrace struct {
	From, To float64
	Mode     string
	Start    bool
	Events   []CueOccurrence
}

// Trace predicts the same schedule as playback, without binding entities,
// invoking game code or moving the editor playhead. A nil endpoint selects
// the start or end of the clip. Decreasing elapsed time traces in reverse.
func (d *Document) Trace(from, to *float64, mode string, start bool) (CueTrace, error) {
	clip := d.Clip()
	t := CueTrace{To: clip.Duration, Mode: mode, Start: start, Events: []CueOccurrence{}}
	if from != nil {
		t.From = *from
	}
	if to != nil {
		t.To = *to
	}
	if t.Mode == "" {
		t.Mode = "once"
	}
	if start && t.From != 0 {
		return CueTrace{}, errors.New("start requires from=0")
	}
	add := func(i int, elapsed float64) {
		q := clip.Cues[i]
		t.Events = append(t.Events, CueOccurrence{
			Index: i, Elapsed: elapsed, Time: q.Time, Event: q.Event, Component: q.Component, Target: q.Target,
		})
	}
	if start {
		d.Plan().StartCues(func(i int) { add(i, 0) })
	}
	if err := d.Plan().VisitCrossings(t.From, t.To, t.Mode, add); err != nil {
		return CueTrace{}, err
	}
	return t, nil
}
