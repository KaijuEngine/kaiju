package style

import (
	"fmt"
	"math"
	"strings"

	"kaijuengine.com/engine/ui/markup/css/syntax"
	"kaijuengine.com/matrix"
)

type Affine = matrix.Affine2D

var IdentityAffine = Affine{1, 0, 0, 1, 0, 0}

func rotation(rad float64) Affine {
	s, c := math.Sincos(rad)
	if math.Abs(s) < 1e-15 {
		s = 0
	}
	if math.Abs(c) < 1e-15 {
		c = 0
	}
	return Affine{c, s, -s, c, 0, 0}
}

type transformOp struct {
	kind string
	x, y Length
	a, b float64
	m    Affine
}
type TransformList []transformOp

func angle(v Value) (float64, bool) {
	switch v.Unit {
	case "deg":
		return v.Num * math.Pi / 180, true
	case "rad":
		return v.Num, true
	case "grad":
		return v.Num * math.Pi / 200, true
	case "turn":
		return v.Num * 2 * math.Pi, true
	}
	return 0, v.Kind == syntax.Number && v.Num == 0
}

// TransformFunctions normalizes individual transform properties to the
// same primitives used by the transform list and its sampler.
func (v Values) TransformFunctions(property string) Values {
	if property == "transform" || len(v) == 1 && (v.Keyword() == "none" || v.Keyword() == "initial" || v.Keyword() == "unset" || v[0].Str == "matrix") {
		return v
	}
	return Values{{Kind: syntax.Function, Str: property, Children: v}}
}

func (v Values) TransformList() (TransformList, error) {
	switch v.Keyword() {
	case "none", "unset", "initial":
		return nil, nil
	}
	list := make(TransformList, 0, len(v))
	for _, f := range v {
		args, err := f.Children.Arguments()
		if err != nil {
			return nil, err
		}
		if !f.IsFunction() || len(args) == 0 {
			return nil, fmt.Errorf("invalid transform %q", f.CSS())
		}
		op := transformOp{kind: f.Str}
		switch f.Str {
		case "matrix":
			if len(args) != 6 {
				return nil, fmt.Errorf("matrix requires six numbers")
			}
			for i, t := range args {
				if t.Kind != syntax.Number {
					return nil, fmt.Errorf("invalid matrix")
				}
				op.m[i] = t.Num
			}
		case "skew", "skewx", "skewy":
			if len(args) > 2 || len(args) == 2 && f.Str != "skew" {
				return nil, fmt.Errorf("invalid skew arguments")
			}
			for i, t := range args {
				r, ok := angle(t)
				if !ok {
					return nil, fmt.Errorf("invalid skew angle")
				}
				if i == 1 || f.Str == "skewy" {
					op.b = r
				} else {
					op.a = r
				}
			}
		case "rotate":
			r, ok := angle(args[0])
			if len(args) != 1 || !ok {
				return nil, fmt.Errorf("invalid rotation")
			}
			op.a = r
		case "translate", "translatex", "translatey", "scale", "scalex", "scaley":
			if len(args) > 2 || len(args) > 1 && (strings.HasSuffix(f.Str, "x") || strings.HasSuffix(f.Str, "y")) {
				return nil, fmt.Errorf("invalid %s arguments", f.Str)
			}
			if strings.HasPrefix(f.Str, "scale") {
				op.kind = "scale"
				op.a, op.b = 1, 1
				for i, t := range args {
					if t.Kind == syntax.Percentage {
						t.Num /= 100
					} else if t.Kind != syntax.Number {
						return nil, fmt.Errorf("invalid scale")
					}
					if i == 1 || f.Str == "scaley" {
						op.b = t.Num
					} else {
						op.a = t.Num
						if len(args) == 1 && f.Str == "scale" {
							op.b = t.Num
						}
					}
				}
			} else {
				op.kind = "translate"
				for i, t := range args {
					l, err := t.Length()
					if err != nil {
						return nil, err
					}
					if i == 1 || f.Str == "translatey" {
						op.y = l
					} else {
						op.x = l
					}
				}
			}
		default:
			return nil, fmt.Errorf("unsupported transform %q", f.Str)
		}
		list = append(list, op)
	}
	return list, nil
}

func (op transformOp) matrix(c LengthContext, size [2]float32) Affine {
	switch op.kind {
	case "scale":
		return Affine{op.a, 0, 0, op.b, 0, 0}
	case "translate":
		c.PercentBasis = size[0]
		x, _ := op.x.Resolve(c)
		c.PercentBasis = size[1]
		y, _ := op.y.Resolve(c)
		return Affine{1, 0, 0, 1, float64(x), float64(y)}
	case "rotate":
		return rotation(op.a)
	case "skew", "skewx", "skewy":
		return Affine{1, math.Tan(op.b), math.Tan(op.a), 1, 0, 0}
	default:
		return op.m
	}
}

func (l TransformList) Matrix(c LengthContext, size [2]float32) Affine {
	m := IdentityAffine
	for _, op := range l {
		m = m.Mul(op.matrix(c, size))
	}
	return m
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func identityOp(kind string) transformOp {
	o := transformOp{kind: kind}
	switch kind {
	case "matrix":
		o.m = IdentityAffine
	case "scale":
		o.a, o.b = 1, 1
	}
	return o
}

type decomposition struct{ x, y, sx, sy, skew, angle float64 }

func decompose(m Affine) (d decomposition, ok bool) {
	det := m[0]*m[3] - m[1]*m[2]
	if math.Abs(det) < 1e-12 {
		return d, false
	}
	d.x, d.y = m[4], m[5]
	d.sx = math.Hypot(m[0], m[1])
	if det < 0 && m[0] < m[3] {
		d.sx = -d.sx
	}
	d.sy = det / d.sx
	d.angle = math.Atan2(m[1]/d.sx, m[0]/d.sx)
	d.skew = (m[0]*m[2] + m[1]*m[3]) / (d.sx * d.sy)
	return d, true
}

func mixMatrix(a, b Affine, t float64) Affine {
	l, ok := decompose(a)
	r, ok2 := decompose(b)
	if !ok || !ok2 {
		if t < .5 {
			return a
		}
		return b
	}
	if (l.sx < 0 && r.sy < 0) || (l.sy < 0 && r.sx < 0) {
		l.sx, l.sy = -l.sx, -l.sy
		l.angle += math.Pi
	}
	angle := l.angle + math.Remainder(r.angle-l.angle, 2*math.Pi)*t
	sy := lerp(l.sy, r.sy, t)
	m := rotation(angle).Mul(Affine{lerp(l.sx, r.sx, t), 0, lerp(l.skew, r.skew, t) * sy, sy, 0, 0})
	m[4], m[5] = lerp(l.x, r.x, t), lerp(l.y, r.y, t)
	return m
}

// interpolatedOp consumes a matching pair, or the remaining suffix when the
// two operations cannot be converted to a common primitive.
func (l TransformList) interpolatedOp(r TransformList, i int, t float64, c LengthContext, size [2]float32) (transformOp, bool) {
	var a, b transformOp
	if i < len(l) {
		a = l[i]
	} else {
		a = identityOp(r[i].kind)
	}
	if i < len(r) {
		b = r[i]
	} else {
		b = identityOp(l[i].kind)
	}
	if a.kind != b.kind {
		left := l[min(i, len(l)):].Matrix(c, size)
		right := r[min(i, len(r)):].Matrix(c, size)
		return transformOp{kind: "matrix", m: mixMatrix(left, right, t)}, true
	}
	if a.kind == "matrix" {
		return transformOp{kind: "matrix", m: mixMatrix(a.m, b.m, t)}, false
	}
	a.a, a.b = lerp(a.a, b.a, t), lerp(a.b, b.b, t)
	if a.kind == "translate" {
		a.x, a.y = a.x.Interpolate(b.x, t), a.y.Interpolate(b.y, t)
	}
	return a, false
}

func (l TransformList) Interpolate(r TransformList, t float64, c LengthContext, size [2]float32) Affine {
	m := IdentityAffine
	for i := range max(len(l), len(r)) {
		op, suffix := l.interpolatedOp(r, i, t, c, size)
		m = m.Mul(op.matrix(c, size))
		if suffix {
			break
		}
	}
	return m
}

func accumulateMatrix(left, right Affine) Affine {
	x, ok := decompose(left)
	y, ok2 := decompose(right)
	if !ok || !ok2 {
		return right
	}
	sy := x.sy + y.sy - 1
	m := rotation(x.angle + y.angle).Mul(Affine{x.sx + y.sx - 1, 0, (x.skew + y.skew) * sy, sy, 0, 0})
	m[4], m[5] = x.x+y.x, x.y+y.y
	return m
}

// Compose combines a transform property with a keyframe endpoint. Keep
// operations typed so a subsequent effect can still interpolate whole turns.
func (l TransformList) Compose(dst, r TransformList, mode Composite, individual bool, c LengthContext, size [2]float32) TransformList {
	if mode == Replace {
		return append(dst, r...)
	}
	if mode == Add && !individual {
		dst = append(dst, l...)
		return append(dst, r...)
	}
	for i := range max(len(l), len(r)) {
		if i >= len(l) {
			return append(dst, r[i:]...)
		}
		if i >= len(r) {
			return append(dst, l[i:]...)
		}
		a, b := l[i], r[i]
		if a.kind != b.kind {
			m := accumulateMatrix(l[i:].Matrix(c, size), r[i:].Matrix(c, size))
			return append(dst, transformOp{kind: "matrix", m: m})
		}
		switch a.kind {
		case "matrix":
			a.m = accumulateMatrix(a.m, b.m)
		case "scale":
			if mode == Add {
				a.a *= b.a
				a.b *= b.b
			} else {
				a.a += b.a - 1
				a.b += b.b - 1
			}
		case "translate":
			a.x = a.x.Add(b.x)
			a.y = a.y.Add(b.y)
		default:
			a.a += b.a
			a.b += b.b
		}
		dst = append(dst, a)
	}
	return dst
}

// InterpolateFunctions retains authored angles and relative lengths when a
// style change needs a new transition endpoint. Frame sampling uses Interpolate.
func (l TransformList) InterpolateFunctions(r TransformList, t float64, c LengthContext, size [2]float32) TransformList {
	switch t {
	case 0:
		return l
	case 1:
		return r
	}
	return l.AppendInterpolated(nil, r, t, c, size)
}

// AppendInterpolated writes a typed sample into caller-owned frame storage.
func (l TransformList) AppendInterpolated(out, r TransformList, t float64, c LengthContext, size [2]float32) TransformList {
	if t == 0 {
		return append(out, l...)
	}
	if t == 1 {
		return append(out, r...)
	}
	for i := range max(len(l), len(r)) {
		op, suffix := l.interpolatedOp(r, i, t, c, size)
		out = append(out, op)
		if suffix {
			break
		}
	}
	return out
}
