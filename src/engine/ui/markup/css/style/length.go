package style

import (
	"fmt"
	"math"

	"kaijuengine.com/engine/ui/markup/css/syntax"
)

// LengthContext supplies CSS-pixel metrics for computing a used length.
type LengthContext struct {
	PixelScale                                           float32 // Device pixels per CSS pixel, defaulting to one.
	FontSize, ParentFontSize, RootFontSize, PercentBasis float32
	ViewportWidth, ViewportHeight, XHeight, ZeroAdvance  float32
}

func (c LengthContext) pixelScale() float32 {
	if c.PixelScale > 0 {
		return c.PixelScale
	}
	return 1
}

const (
	pixels = iota
	percentage
	em
	rem
	ex
	ch
	vw
	vh
	vmin
	vmax
	basisCount
)

var units = map[string]struct {
	basis int
	scale float64
}{
	"px": {pixels, 1}, "in": {pixels, 96}, "cm": {pixels, 96 / 2.54}, "mm": {pixels, 96 / 25.4},
	"q": {pixels, 96 / 101.6}, "pt": {pixels, 96.0 / 72}, "pc": {pixels, 16},
	"em": {em, 1}, "rem": {rem, 1}, "ex": {ex, 1}, "ch": {ch, 1},
	"vw": {vw, .01}, "vh": {vh, .01}, "vmin": {vmin, .01}, "vmax": {vmax, .01},
}

// Length is a sum of absolute pixels and coefficients for font, viewport,
// and percentage bases. Its zero value is 0px.
type Length struct{ coefficients [basisCount]float64 }

func PixelLength(px float64) Length { return Length{coefficients: [basisCount]float64{pixels: px}} }

func (l Length) Add(b Length) Length {
	for i := range l.coefficients {
		l.coefficients[i] += b.coefficients[i]
	}
	return l
}

func (l Length) Interpolate(end Length, t float64) Length {
	for i := range l.coefficients {
		l.coefficients[i] = lerp(l.coefficients[i], end.coefficients[i], t)
	}
	return l
}

// SetComputedLength reuses storage owned by a single presentation value.
func (v *Value) SetComputedLength(l Length) {
	if v.calc == nil {
		*v = Value{Kind: syntax.Function, Str: "calc", calc: new(calcResult)}
	}
	v.calc.value = quantity{Length: l}
}

func (l Length) Resolve(c LengthContext) (float32, error) {
	x, zero := c.XHeight, c.ZeroAdvance
	if x == 0 {
		x = c.FontSize / 2
	}
	if zero == 0 {
		zero = c.FontSize / 2
	}
	bases := [basisCount]float32{c.pixelScale(), c.PercentBasis, c.FontSize, c.RootFontSize, x, zero, c.ViewportWidth, c.ViewportHeight, min(c.ViewportWidth, c.ViewportHeight), max(c.ViewportWidth, c.ViewportHeight)}
	var total float64
	for i, coef := range l.coefficients {
		total += coef * float64(bases[i])
	}
	n := float32(total)
	if math.IsInf(float64(n), 0) || math.IsNaN(float64(n)) {
		return 0, fmt.Errorf("nonfinite length")
	}
	return n, nil
}

// ResolveWithPercentage retains the containing-box coefficient for lengths
// whose percentage basis is established at layout or paint time.
func (l Length) ResolveWithPercentage(c LengthContext) (fixed, fraction float32, err error) {
	c.PercentBasis = 0
	fixed, err = l.Resolve(c)
	return fixed, float32(l.coefficients[percentage]), err
}

func (v Value) IsLength() bool {
	switch v.Kind {
	case syntax.Number:
		return v.Num == 0
	case syntax.Percentage:
		return true
	case syntax.Dimension:
		_, ok := units[v.Unit]
		return ok
	case syntax.Function:
		if v.Str == "calc" {
			_, err := v.Length()
			return err == nil
		}
	}
	return false
}

// IsAbsoluteLength reports whether v is zero or a length in absolute units,
// which resolves without a font, viewport or percentage basis.
func (v Value) IsAbsoluteLength() bool {
	switch v.Kind {
	case syntax.Number:
		return v.Num == 0
	case syntax.Dimension:
		u, ok := units[v.Unit]
		return ok && u.basis == pixels
	}
	return false
}

func (v Value) Length() (Length, error) {
	if v.Kind == syntax.LeftParen {
		return Length{}, fmt.Errorf("parenthesized expression outside calc()")
	}
	q, err := v.quantity()
	if err != nil {
		return Length{}, err
	}
	if q.scalar && q.coefficients[pixels] != 0 {
		return Length{}, fmt.Errorf("unitless number is not a length: %s", v.CSS())
	}
	return q.Length, nil
}

func (v Value) ResolveLength(c LengthContext) (float32, error) {
	l, err := v.Length()
	if err != nil {
		return 0, err
	}
	return l.Resolve(c)
}

type quantity struct {
	Length
	scalar bool
}
type calcResult struct {
	value quantity
	err   error
}

func (v *Value) prepareCalc() {
	if v.IsFunction() && v.Str == "calc" && !v.Children.HasVariables() {
		q, err := evaluateCalc(v.Children)
		v.calc = &calcResult{q, err}
	}
}

func (v Value) quantity() (quantity, error) {
	var q quantity
	switch v.Kind {
	case syntax.Number:
		q.scalar = true
		q.coefficients[pixels] = v.Num
	case syntax.Percentage:
		q.coefficients[percentage] = v.Num / 100
	case syntax.Dimension:
		u, ok := units[v.Unit]
		if !ok {
			return q, fmt.Errorf("unsupported length unit %q", v.Unit)
		}
		q.coefficients[u.basis] = v.Num * u.scale
	case syntax.Function, syntax.LeftParen:
		if v.Kind == syntax.Function && v.Str != "calc" {
			return q, fmt.Errorf("unexpected function %q", v.Str)
		}
		if v.calc != nil {
			return v.calc.value, v.calc.err
		}
		return evaluateCalc(v.Children)
	default:
		return q, fmt.Errorf("expected length, got %q", v.CSS())
	}
	return q, nil
}

// Fold products before sums. Multiplication and division by a scalar keep a
// length linear, so resizing a box only requires applying the new bases.
func evaluateCalc(v Values) (quantity, error) {
	var sum, product quantity
	add, op := "", ""
	for i, t := range v {
		if i%2 == 0 {
			q, err := t.quantity()
			if err != nil {
				return sum, err
			}
			switch op {
			case "*", "/":
				if op == "*" && product.scalar {
					product, q = q, product
				}
				if !q.scalar {
					return sum, fmt.Errorf("calc requires a scalar factor or divisor")
				}
				scale := q.coefficients[pixels]
				if op == "/" {
					if scale == 0 {
						return sum, fmt.Errorf("division by zero in calc")
					}
					scale = 1 / scale
				}
				for j := range product.coefficients {
					product.coefficients[j] *= scale
				}
			default:
				product = q
			}
			continue
		}
		op = t.Str
		if t.Kind != syntax.Delim {
			return sum, fmt.Errorf("expected calc operator")
		}
		switch op {
		case "*", "/":
			continue
		case "+", "-":
			if t.gap == "" || i+1 == len(v) || v[i+1].gap == "" {
				return sum, fmt.Errorf("calc addition and subtraction require whitespace")
			}
			if add == "" {
				sum = product
			} else if err := sum.add(product, add); err != nil {
				return sum, err
			}
			add = op
		default:
			return sum, fmt.Errorf("unknown calc operator %q", op)
		}
	}
	if len(v) == 0 || len(v)%2 == 0 {
		return sum, fmt.Errorf("missing calc operand")
	}
	// A product with no preceding sum is the entire expression.
	if add == "" {
		return product, nil
	}
	err := sum.add(product, add)
	return sum, err
}
func (q *quantity) add(rhs quantity, op string) error {
	if q.scalar != rhs.scalar {
		return fmt.Errorf("incompatible calc dimensions")
	}
	for i, n := range rhs.coefficients {
		if op == "-" {
			q.coefficients[i] -= n
		} else {
			q.coefficients[i] += n
		}
	}
	return nil
}
