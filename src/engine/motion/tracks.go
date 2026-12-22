package motion

import (
	"fmt"
	"sort"

	"kaijuengine.com/engine/systems/tweening"
	"kaijuengine.com/matrix"
)

// Track animates one property in seconds. Specify either From, To and
// Duration, or one or more Keyframes starting at zero. A lone key holds
// its value across the clip. Ease defaults to linear. Units "glyph" and
// "word" apply transforms after text layout.
type Track struct {
	Property        string
	From, To        any
	Start, Duration float64
	Ease            string
	Keyframes       []Keyframe
	Unit            string
	Stagger         float64
	Path            *Path // follow: in the animated shape's parent coordinates
	Orient          bool  // follow: rotate the local X axis along the tangent
	Reverse         bool  // glyph or word: start with the last unit
}

// Keyframe.Time is relative to Track.Start. Ease overrides the track's
// easing on the segment from this key to the next.
type Keyframe struct {
	Time  float64
	Value any
	Ease  string
}

const (
	LinearEase = "linear"
	InCubic    = "inCubic"
	OutCubic   = "outCubic"
	InOutCubic = "inOutCubic"
	OutExpo    = "outExpo"
	OutBack    = "outBack"
)

var trackEasing = func() map[string]tweening.Easing {
	e := map[string]tweening.Easing{"": tweening.EasingLinear, LinearEase: tweening.EasingLinear}
	// Each easing family in tweening is ordered in, out, in-and-out.
	for name, first := range map[string]tweening.Easing{
		"Sine": tweening.EasingInSine, "Quad": tweening.EasingInQuad,
		"Cubic": tweening.EasingInCubic, "Quart": tweening.EasingInQuart,
		"Quint": tweening.EasingInQuint, "Expo": tweening.EasingInExpo,
		"Circ": tweening.EasingInCirc, "Back": tweening.EasingInBack,
		"Elastic": tweening.EasingInElastic, "Bounce": tweening.EasingInBounce,
	} {
		e["in"+name], e["out"+name], e["inOut"+name] = first, first+1, first+2
	}
	return e
}()

type trackKey struct {
	time  float64
	value matrix.Vec4
	ease  tweening.Easing
}

type compiledTrack struct {
	start, stagger  float64
	keys            []trackKey
	path            *Path
	orient, reverse bool
}

// Tracks writing the same channel hold their last pose until the next
// starts. Sampling uses only authored keys, even when seeking backwards.
type trackChannel struct {
	property, unit string
	clips          []compiledTrack
}

func trackScalar(raw any) (matrix.Float, error) {
	var n matrix.Float
	switch v := raw.(type) {
	case int:
		n = matrix.Float(v)
	case int64:
		n = matrix.Float(v)
	case float32:
		n = matrix.Float(v)
	case float64:
		n = matrix.Float(v)
	default:
		return 0, fmt.Errorf("expected a number")
	}
	if !(n >= -1e6 && n <= 1e6) {
		return 0, fmt.Errorf("number outside [-1e6,1e6]")
	}
	return n, nil
}

func trackValue(property string, raw any) (matrix.Vec4, error) {
	var v matrix.Vec4
	switch property {
	case "fill", "stroke":
		str, ok := raw.(string)
		if !ok {
			return v, fmt.Errorf("expected a hex color")
		}
		p := hex(str)
		for i, c := range p.a {
			v[i] = matrix.Float(c)
		}
		return v, p.err
	case "position", "pivot", "scale":
		var a, b any
		switch p := raw.(type) {
		case matrix.Vec2:
			a, b = p[0], p[1]
		case []any:
			if len(p) == 2 {
				a, b = p[0], p[1]
			}
		}
		x, errX := trackScalar(a)
		y, errY := trackScalar(b)
		if errX != nil || errY != nil {
			return v, fmt.Errorf("expected a numeric pair in [-1e6,1e6]")
		}
		v[0], v[1] = x, y
	default:
		n, err := trackScalar(raw)
		if err != nil {
			return v, err
		}
		switch property {
		case "opacity", "follow", "trimStart", "trimEnd":
			if n < 0 || n > 1 {
				return v, fmt.Errorf("expected a fraction in [0,1]")
			}
		case "width", "height", "radius", "strokeWidth", "size", "blur":
			if n < 0 {
				return v, fmt.Errorf("expected a non-negative value")
			}
		case "x", "y", "rotation", "scaleX", "scaleY", "tracking", "number":
		default:
			return v, fmt.Errorf("unknown property %q", property)
		}
		v[0] = n
	}
	return v, nil
}

// Validate checks timing, interpolation and endpoints without a target.
func (t Track) Validate() error {
	_, err := t.compile()
	return err
}

func (t Track) compile() (compiledTrack, error) {
	c := compiledTrack{start: t.Start, stagger: t.Stagger, path: t.Path, orient: t.Orient, reverse: t.Reverse}
	if !(t.Start >= 0 && t.Stagger >= 0) || matrix.IsInf(t.Start+t.Stagger, 0) {
		return c, fmt.Errorf("start and stagger must be non-negative and finite")
	}
	if t.Unit == "" {
		if t.Reverse {
			return c, fmt.Errorf("reverse requires glyph or word unit")
		}
		if t.Stagger != 0 {
			return c, fmt.Errorf("stagger requires glyph or word unit")
		}
	} else {
		if t.Unit != "glyph" && t.Unit != "word" {
			return c, fmt.Errorf("unknown text unit %q", t.Unit)
		}
		switch t.Property {
		case "position", "x", "y", "rotation", "scale", "scaleX", "scaleY", "opacity":
		default:
			return c, fmt.Errorf("unsupported text unit property %q", t.Property)
		}
	}
	if t.Property == "follow" {
		if t.Path == nil || t.Path.Truncated() || t.Path.Length() == 0 {
			return c, fmt.Errorf("follow needs a complete nonempty path")
		}
	} else if t.Path != nil || t.Orient {
		return c, fmt.Errorf("path and orient apply only to follow")
	}
	if _, ok := trackEasing[t.Ease]; !ok {
		return c, fmt.Errorf("unknown ease %q", t.Ease)
	}
	frames := t.Keyframes
	if frames == nil {
		frames = []Keyframe{{Value: t.From}, {Time: t.Duration, Value: t.To}}
	} else if len(frames) == 0 || t.From != nil || t.To != nil || t.Duration != 0 {
		return c, fmt.Errorf("use at least one keyframe instead of from, to and duration")
	}
	c.keys = make([]trackKey, len(frames))
	for i, k := range frames {
		if i == 0 && k.Time != 0 || i > 0 && !(k.Time > frames[i-1].Time) || matrix.IsInf(k.Time+t.Start, 0) {
			return c, fmt.Errorf("key times must start at zero and increase strictly")
		}
		name := k.Ease
		if name == "" {
			name = t.Ease
		}
		easing, ok := trackEasing[name]
		if !ok {
			return c, fmt.Errorf("unknown ease %q", name)
		}
		value, err := trackValue(t.Property, k.Value)
		if err != nil {
			return c, fmt.Errorf("key %d: %w", i+1, err)
		}
		c.keys[i] = trackKey{k.Time, value, easing}
	}
	return c, nil
}

// EaseAt uses the playback easing for a normalized segment in the editor.
func EaseAt(name string, t float32) float32 {
	if ease, ok := trackEasing[name]; ok {
		return ease.Apply(t)
	}
	return t
}

func (c compiledTrack) sample(t float64) matrix.Vec4 {
	keys := c.keys
	if t <= 0 {
		return keys[0].value
	}
	if t >= keys[len(keys)-1].time {
		return keys[len(keys)-1].value
	}
	i := sort.Search(len(keys), func(i int) bool { return keys[i].time >= t })
	a, b := keys[i-1], keys[i]
	if t == b.time {
		return b.value
	}
	u := a.ease.Apply(float32((t - a.time) / (b.time - a.time)))
	return matrix.Vec4Lerp(a.value, b.value, matrix.Float(u))
}

func (c *compiledTrack) unitStart(index, last int) float64 {
	if c.reverse {
		index = max(0, last-index)
	}
	return c.start + float64(index)*c.stagger
}

// Select by actual start time. Successive tracks on the same property may
// have different stagger intervals and run in opposite directions.
func (ch trackChannel) at(t float64, index, last int) (compiledTrack, matrix.Vec4) {
	chosen := ch.clips[0]
	begin := chosen.unitStart(index, last)
	for _, next := range ch.clips[1:] {
		when := next.unitStart(index, last)
		if when <= t && (begin > t || when >= begin) || when > t && when < begin {
			chosen, begin = next, when
		}
	}
	return chosen, chosen.sample(t - begin)
}
