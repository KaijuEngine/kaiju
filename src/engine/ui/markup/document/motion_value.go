package document

import (
	"slices"
	"strings"

	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/css/syntax"
)

type motionKind uint8

const (
	discreteMotion motionKind = iota
	numberMotion
	colorMotion
	lengthMotion
	transformMotion
	pairMotion
	displayMotion
	visibilityMotion
)

type motionValue struct {
	kind           motionKind
	raw            style.Values
	number         float64
	color          style.Color
	length, second style.Length
	transform      style.TransformList
	prepared       func()
	underlying     bool
}

func compileMotionValue(p string, v style.Values) motionValue {
	m := motionValue{kind: propertyKind(p), raw: v}
	if len(v) == 0 {
		return motionValue{raw: v}
	}
	var err error
	switch m.kind {
	case numberMotion:
		m.number = v[0].Num
		if v[0].Kind == syntax.Percentage {
			m.number /= 100
		}
		m.number = max(0, min(1, m.number))
	case colorMotion:
		m.color, err = v[0].Color()
	case lengthMotion:
		switch {
		case p == "font-size":
			m.length, err = v[0].FontSizeLength()
		case strings.HasPrefix(p, "border-") && strings.HasSuffix(p, "-width"):
			m.length, err = v[0].BorderWidthLength()
		case (p == "row-gap" || p == "column-gap") && v.Keyword() == "normal":
		default:
			m.length, err = v[0].Length()
		}
	case pairMotion:
		if p == "transform-origin" {
			pair, e := v.TransformOriginLengths()
			m.length, m.second, err = pair[0], pair[1], e
		} else {
			m.length, err = v[0].Length()
			if err == nil {
				m.second, err = v[len(v)-1].Length()
			}
		}
	case visibilityMotion:
		if k := v.Keyword(); k != "visible" && k != "hidden" {
			m.kind = discreteMotion
		}
	case displayMotion:
		if _, ok := v.Display(); !ok {
			m.kind = discreteMotion
		}
	case transformMotion:
		m.transform, err = v.TransformFunctions(p).TransformList()
	}
	if err != nil {
		m.kind = discreteMotion
	}
	return m
}

func sameMotionValue(a, b motionValue) bool {
	if a.kind != b.kind {
		return false
	}
	switch a.kind {
	case numberMotion:
		return a.number == b.number
	case colorMotion:
		return a.color == b.color
	case pairMotion, lengthMotion:
		return a.length == b.length && a.second == b.second
	case transformMotion:
		return slices.Equal(a.transform, b.transform)
	}
	return propertyValuesEqual(a.raw, b.raw)
}

type motionOutput struct {
	token        style.Values
	children     style.Values
	index        int
	lastKind     motionKind
	lastDiscrete style.Values
	valid        bool
}

func (o *motionOutput) init() {
	o.token = make(style.Values, 2)
	o.children = make(style.Values, 6)
	for i := range o.children {
		o.children[i].Kind = syntax.Number
	}
}

func (e *Element) motionContext() (style.LengthContext, [2]float32) {
	c := e.fontContext(e.CSSFontSize(), e.CSSRootFontSize())
	size := e.UI.Layout().PixelSize()
	return c, [2]float32{float32(size[0]), float32(size[1])}
}

// snapshotMotion keeps a computed value beyond the current frame. A painted
// matrix has already lost whole turns and the percentage basis for translations.
func (e *Element) snapshotMotion(name string, a, b *motionValue, t float64, shown style.Values) motionValue {
	if a.kind == transformMotion && b.kind == transformMotion {
		ctx, size := e.motionContext()
		return motionValue{kind: transformMotion, transform: a.transform.AppendInterpolated(nil, b.transform, t, ctx, size)}
	}
	if shown != nil {
		return compileMotionValue(name, shown.CloneComputed())
	}
	var output motionOutput
	output.init()
	v, _ := output.write(name, e, a, b, t)
	return compileMotionValue(name, v)
}

// write updates preallocated tokens consumed by the native property setters.
func (o *motionOutput) write(p string, e *Element, a, b *motionValue, t float64) (style.Values, bool) {
	k := a.kind
	if k != b.kind {
		k = discreteMotion
	}
	changed := !o.valid || o.lastKind != k
	o.valid, o.lastKind = true, k
	v := &o.token[0]
	switch k {
	case numberMotion:
		n := max(0, min(1, a.number+(b.number-a.number)*t))
		changed = changed || v.Num != n
		*v = style.Value{Kind: syntax.Number, Num: n}
	case pairMotion, lengthMotion:
		l := a.length.Interpolate(b.length, t)
		old, _ := v.Length()
		changed = changed || old != l
		v.SetComputedLength(l)
		if k == pairMotion {
			l = a.second.Interpolate(b.second, t)
			old, _ = o.token[1].Length()
			changed = changed || old != l
			o.token[1].SetComputedLength(l)
			return o.token, changed
		}
	case colorMotion:
		current := e.motionColor(p)
		x, y := a.color.Resolve(current), b.color.Resolve(current)
		f := float32(t)
		// Clamp alpha when converting the final premultiplied stack to RGBA.
		alpha := max(0, min(1, x[3]+(y[3]-x[3])*f))
		for i := 0; i < 4; i++ {
			n := alpha
			if i < 3 {
				n = 0
				if alpha > 0 {
					n = 255 * (x[i]*x[3]*(1-f) + y[i]*y[3]*f) / alpha
				}
			}
			newValue := float64(n)
			changed = changed || o.children[i].Num != newValue
			o.children[i].Num = newValue
		}
		*v = style.Value{Kind: syntax.Function, Str: "rgba", Children: o.children[:4]}
	case transformMotion:
		ctx, size := e.motionContext()
		m := a.transform.Interpolate(b.transform, t, ctx, size)
		empty := t == 0 && len(a.transform) == 0 || t == 1 && len(b.transform) == 0 || len(a.transform)+len(b.transform) == 0
		if empty {
			changed = changed || v.Str != "none"
			*v = style.Value{Kind: syntax.Ident, Str: "none"}
			break
		}
		changed = changed || v.Str != "matrix"
		for i, n := range m {
			changed = changed || o.children[i].Num != n
			o.children[i].Num = n
		}
		*v = style.Value{Kind: syntax.Function, Str: "matrix", Children: o.children}
	default:
		raw := a.raw
		if useRight(k, a, b, t) {
			raw = b.raw
		}
		equal := len(raw) == len(o.lastDiscrete) && (len(raw) == 0 || &raw[0] == &o.lastDiscrete[0])
		o.lastDiscrete = raw
		return raw, changed || !equal
	}
	return o.token[:1], changed
}

func useRight(k motionKind, a, b *motionValue, t float64) bool {
	switch k {
	case displayMotion:
		if a.raw.Keyword() == "none" {
			return t > 0
		}
		if b.raw.Keyword() == "none" {
			return t >= 1
		}
	case visibilityMotion:
		if a.raw.Keyword() == "visible" {
			return t >= 1
		}
		if b.raw.Keyword() == "visible" {
			return t > 0
		}
	}
	return t >= .5
}

type motionKey struct {
	offset       float64
	value        motionValue
	ease         style.Easing
	ownEase      bool
	composite    style.Composite
	ownComposite bool
}
type playbackTrack struct {
	property string
	keys     []motionKey
}

func (t *playbackTrack) interval(phase float64, ease style.Easing, before bool) (*motionKey, *motionKey, float64) {
	keys := t.keys
	i, j := 0, len(keys)-1
	for j-i > 1 {
		mid := (i + j) / 2
		if keys[mid].offset <= phase {
			i = mid
		} else {
			j = mid
		}
	}
	left, right := &keys[i], &keys[j]
	if left.ownEase {
		ease = left.ease
	}
	f := (phase - left.offset) / (right.offset - left.offset)
	f = ease.At(f, before)
	return left, right, f
}
