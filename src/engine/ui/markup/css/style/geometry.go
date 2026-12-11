package style

import (
	"fmt"
	"math"
	"strings"

	"kaijuengine.com/engine/ui/markup/css/syntax"
)

// GridLines returns one-based grid lines. Zero represents an automatic line.
func (v Values) GridLines() (int, int, error) {
	left, right, slash := v.SplitSlash()
	if len(left) == 0 || (slash && len(right) == 0) {
		return 0, 0, fmt.Errorf("missing grid line")
	}
	line := func(tokens Values) (int, bool, error) {
		if len(tokens) == 0 {
			return 0, false, nil
		}
		switch tokens.Keyword() {
		case "auto", "initial", "inherit", "unset":
			return 0, false, nil
		}
		span := len(tokens) == 2 && strings.EqualFold(tokens[0].Str, "span")
		if span {
			tokens = tokens[1:]
		}
		if len(tokens) == 1 {
			if n, ok := tokens[0].PositiveInt(); ok {
				return n, span, nil
			}
		}
		return 0, false, fmt.Errorf("invalid grid line %q", tokens.CSS())
	}
	start, startSpan, err := line(left)
	if err != nil {
		return 0, 0, err
	}
	end, endSpan, err := line(right)
	if err != nil {
		return 0, 0, err
	}
	switch {
	case startSpan && (end == 0 || endSpan), endSpan && start == 0:
		return 0, 0, fmt.Errorf("a grid span requires an explicit opposite line")
	case startSpan:
		start = max(1, end-start)
	case endSpan:
		if end > math.MaxInt-start {
			return 0, 0, fmt.Errorf("grid line exceeds integer range")
		}
		end = start + end
	}
	if end != 0 && start >= end {
		return 0, 0, fmt.Errorf("grid end must follow start")
	}
	return start, end, nil
}

// Ratio accepts a positive number or the quotient of two positive numbers.
func (v Values) Ratio() (float32, bool) {
	left, right, slash := v.SplitSlash()
	if len(left) != 1 || slash && len(right) != 1 {
		return 0, false
	}
	n, ok := left[0].Number()
	if !ok || n <= 0 {
		return 0, false
	}
	if slash {
		d, ok := right[0].Number()
		if !ok || d <= 0 {
			return 0, false
		}
		n /= d
	}
	return n, !math.IsInf(float64(n), 0)
}

func (v Values) TransformOrigin() ([2]float32, error) {
	origin, _, err := v.TransformOriginComponents(LengthContext{})
	return origin, err
}

func (v Values) TransformOriginComponents(ctx LengthContext) (origin, offset [2]float32, err error) {
	lengths, err := v.TransformOriginLengths()
	if err != nil {
		return origin, offset, err
	}
	for i, l := range lengths {
		offset[i], origin[i], err = l.ResolveWithPercentage(ctx)
		if err != nil {
			break
		}
	}
	return
}

func (v Values) TransformOriginLengths() (lengths [2]Length, err error) {
	if len(v) < 1 || len(v) > 2 {
		return lengths, fmt.Errorf("expected one or two transform-origin values")
	}
	center := Value{Kind: syntax.Percentage, Num: 50}
	pair := [2]Value{v[0], center}
	if len(v) == 2 {
		pair[1] = v[1]
	}
	if v.Keyword() == "initial" || v.Keyword() == "unset" {
		pair = [2]Value{center, center}
	}
	if pair[0].Str == "top" || pair[0].Str == "bottom" || pair[1].Str == "left" || pair[1].Str == "right" {
		pair[0], pair[1] = pair[1], pair[0]
	}
	for i, t := range pair {
		switch {
		case t.Str == "center":
			t = center
		case i == 0 && t.Str == "left" || i == 1 && t.Str == "top":
			t = Value{Kind: syntax.Percentage}
		case i == 0 && t.Str == "right" || i == 1 && t.Str == "bottom":
			t = Value{Kind: syntax.Percentage, Num: 100}
		}
		lengths[i], err = t.Length()
		if err != nil {
			return
		}
	}
	return
}
