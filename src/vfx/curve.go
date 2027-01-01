package vfx

import (
	"encoding/json/jsontext"
	"encoding/json/v2"

	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// CurveKey specifies normalized particle age and interpolation to the next
// value. For bezier, Handles holds (x1, y1, x2, y2) in the segment's unit
// square. The same timing model drives scalar curves and color gradients.
type CurveKey struct {
	Time    matrix.Float `json:"time"`
	Ease    string       `json:"ease,omitempty"`
	Handles matrix.Vec4  `json:"handles,omitzero"`
}

// A time of zero must survive the effect encoder's omit-zero option. Keep
// it distinct from a missing time in authored data as well.
type wireCurveKey struct {
	Time    *matrix.Float `json:"time"`
	Ease    string        `json:"ease,omitempty"`
	Handles matrix.Vec4   `json:"handles,omitzero"`
}

func (k CurveKey) MarshalJSONTo(e *jsontext.Encoder) error {
	return json.MarshalEncode(e, wireCurveKey{&k.Time, k.Ease, k.Handles})
}

func (k *CurveKey) UnmarshalJSONFrom(d *jsontext.Decoder) error {
	var raw wireCurveKey
	if err := json.UnmarshalDecode(d, &raw); err != nil {
		return err
	}
	if raw.Time == nil {
		return localization.Errorf("curve key requires time")
	}
	*k = CurveKey{*raw.Time, raw.Ease, raw.Handles}
	return nil
}

func validateKeys(field string, keys []CurveKey, n int) error {
	if len(keys) == 0 {
		return nil
	}
	if len(keys) != n {
		return localization.Errorf("appearance.%sKeys needs one entry per %s value (%d)", field, field, n)
	}
	for i, k := range keys {
		if !(k.Time >= 0 && k.Time <= 1) || i > 0 && k.Time <= keys[i-1].Time {
			return localization.Errorf("appearance.%sKeys[%d].time must increase strictly in [0,1]", field, i)
		}
		if k.Ease != "bezier" && k.Handles != (matrix.Vec4{}) {
			return localization.Errorf("appearance.%sKeys[%d].handles requires bezier easing", field, i)
		}
		if i == n-1 && k.Ease != "" && k.Ease != "linear" {
			return localization.Errorf("appearance.%sKeys[%d] has no following segment to ease", field, i)
		}
		switch k.Ease {
		case "", "linear", "step", "smooth", "in", "out":
		case "bezier":
			for _, v := range k.Handles {
				if !(v >= 0 && v <= 1) {
					return localization.Errorf("appearance.%sKeys[%d].handles must be in [0,1]", field, i)
				}
			}
		default:
			return localization.Errorf("appearance.%sKeys[%d] has unknown ease %q", field, i, k.Ease)
		}
	}
	return nil
}

func (p *layerPlan) compileCurves(a *Appearance) error {
	if err := validateKeys("size", a.SizeKeys, len(a.Size)); err != nil {
		return err
	}
	if err := validateKeys("color", a.ColorKeys, len(a.Color)); err != nil {
		return err
	}
	if err := validateKeys("opacity", a.OpacityKeys, len(a.Opacity)); err != nil {
		return err
	}
	size, opacity := a.SizeRange, a.OpacityRange
	if size == (matrix.Vec2{}) {
		size = matrix.Vec2One()
	}
	if opacity == (matrix.Vec2{}) {
		opacity = matrix.Vec2One()
	}
	if !(size[0] >= 0 && size[0] <= size[1] && size[1] <= 1) {
		return localization.Errorf("appearance.sizeRange requires ordered multipliers in [0,1]")
	}
	if !(opacity[0] >= 0 && opacity[0] <= opacity[1] && opacity[1] <= 1) {
		return localization.Errorf("appearance.opacityRange requires ordered multipliers in [0,1]")
	}
	if size != matrix.Vec2One() || opacity != matrix.Vec2One() {
		p.variation = &styleVariation{size, opacity}
	}
	return nil
}

type styleVariation struct {
	size, opacity matrix.Vec2
}

// Phase survives swaps, tile compaction and strip expansion. Scramble its
// seeded 24 bits for opacity so larger particles aren't always brighter.
// No additional random draws or per-particle storage are needed.
func (l *layerPlan) varyStyle(b *Sprite) {
	v := l.variation
	size := matrix.Lerp(v.size[0], v.size[1], b.Phase)
	phase := matrix.Float((uint32(b.Phase*(1<<24))*0x9e3779b9)>>8) * (1.0 / (1 << 24))
	b.Width *= size
	b.Height *= size
	b.Color[3] *= float32(matrix.Lerp(v.opacity[0], v.opacity[1], phase))
}

// CurveSegment returns the two value indices and eased blend at normalized
// age t. Both the inspector and the compiler use this evaluator. Call with
// validated timing keys matching n values, or nil for even linear spacing.
func CurveSegment(keys []CurveKey, n int, t matrix.Float) (int, int, matrix.Float) {
	if n <= 1 {
		return 0, 0, 0
	}
	if len(keys) == 0 {
		x := matrix.Clamp(t, 0, 1) * matrix.Float(n-1)
		i := int(x)
		return i, min(i+1, n-1), x - matrix.Float(i)
	}
	if t <= keys[0].Time {
		return 0, 0, 0
	}
	if t >= keys[n-1].Time {
		return n - 1, n - 1, 0
	}
	lo, hi := 0, n-1
	for hi-lo > 1 {
		mid := (lo + hi) / 2
		if t >= keys[mid].Time {
			lo = mid
		} else {
			hi = mid
		}
	}
	k := &keys[lo]
	x := (t - k.Time) / (keys[hi].Time - k.Time)
	switch k.Ease {
	case "step":
		x = 0
	case "smooth":
		x = x * x * (3 - 2*x)
	case "in":
		x *= x
	case "out":
		x *= 2 - x
	case "bezier":
		x = bezierEase(k.Handles, x)
	}
	return lo, hi, x
}

// Each coordinate is a cubic from zero to one. Invert X before sampling Y
// so both time handles affect the result. Bisection also handles vertical
// tangents. Only the compiler and the editor ever pay this cost.
func bezierEase(handles matrix.Vec4, x matrix.Float) matrix.Float {
	if x <= 0 || x >= 1 {
		return x
	}
	cubic := func(a, b, t matrix.Float) matrix.Float {
		u := 1 - t
		return t * (3*u*(a*u+b*t) + t*t)
	}
	lo, hi := matrix.Float(0), matrix.Float(1)
	for range 22 {
		t := (lo + hi) * .5
		v := cubic(handles[0], handles[2], t)
		if v == x {
			lo, hi = t, t
			break
		}
		if v < x {
			lo = t
		} else {
			hi = t
		}
	}
	return matrix.Clamp(cubic(handles[1], handles[3], (lo+hi)*.5), 0, 1)
}
