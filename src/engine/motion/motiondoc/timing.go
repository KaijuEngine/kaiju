package motiondoc

// TrackTiming exposes the resolved local clock to authoring tools. Keys are
// relative to Start and include the implicit from/to pair for simple tracks.
type TrackTiming struct {
	Start, Duration, Spread float64
	Keys                    []float64
}

func (t TrackTiming) End() float64 { return t.Start + t.Duration + t.Spread }

// TrackTimings uses the same binding and anchor resolution as Compile. Call
// on an already validated versioned document, only when its inputs change.
// Linked assets have their own local identities and are edited separately.
func (d Document) TrackTimings(overrides map[string]any) (map[string]TrackTiming, error) {
	resolved, _, err := d.resolve(overrides)
	if err != nil {
		return nil, err
	}
	text := map[string]string{}
	shapes, _ := resolved["shapes"].([]any)
	if err := identifyShapes(shapes, text, 1); err != nil {
		return nil, err
	}
	tracks, _ := resolved["tracks"].([]any)
	source, _ := d["tracks"].([]any)
	out := make(map[string]TrackTiming, len(tracks))
	for i, raw := range tracks {
		o := read(raw)
		id := source[i].(map[string]any)["id"].(string)
		timing := TrackTiming{Start: o.seconds("start")}
		target := o.str("target")
		timing.Spread = o.seconds("stagger") * textGaps(text[target], o.fields["unit"])
		if o.has("keyframes") {
			for _, raw := range o.list("keyframes", maxKeys) {
				k := read(raw)
				timing.Duration = k.seconds("time")
				if k.err != nil {
					return nil, k.err
				}
				timing.Keys = append(timing.Keys, timing.Duration)
			}
		} else {
			timing.Duration = o.seconds("duration")
			timing.Keys = []float64{0, timing.Duration}
		}
		if o.err != nil {
			return nil, o.err
		}
		out[id] = timing
	}
	return out, nil
}
