package style

import (
	"encoding/hex"
	"fmt"
	"math"
	"strings"

	"kaijuengine.com/engine/ui/markup/css/syntax"
)

type Color struct {
	RGBA    [4]float32
	Current bool
}

func (c Color) Resolve(current [4]float32) [4]float32 {
	if c.Current {
		return current
	}
	return c.RGBA
}

// Arguments accepts the comma-separated and space-separated forms used by the
// supported CSS functions. An empty member or multi-value comma member fails.
func (v Values) Arguments() (Values, error) {
	for _, tok := range v {
		if tok.Kind == syntax.Comma {
			var out Values
			for _, g := range v.Groups() {
				if len(g) != 1 {
					return nil, fmt.Errorf("invalid function argument")
				}
				out = append(out, g[0])
			}
			return out, nil
		}
	}
	return v, nil
}
func (v Value) Color() (Color, error) {
	var c Color
	if v.IsFunction() && (v.Str == "rgb" || v.Str == "rgba") {
		args, alpha, slash := v.Children.SplitSlash()
		parts, err := args.Arguments()
		if err != nil {
			return c, err
		}
		if slash {
			if len(alpha) != 1 || len(parts) != 3 {
				return c, fmt.Errorf("invalid RGB alpha")
			}
			parts = append(parts[:len(parts):len(parts)], alpha[0])
		}
		if len(parts) != 3 && len(parts) != 4 {
			return c, fmt.Errorf("expected three color channels and optional alpha")
		}
		c.RGBA[3] = 1
		for i, t := range parts {
			scale := 255.
			if i == 3 {
				scale = 1
			}
			switch t.Kind {
			case syntax.Percentage:
				scale = 100
			case syntax.Number:
			default:
				return c, fmt.Errorf("invalid color channel %q", t.CSS())
			}
			c.RGBA[i] = float32(max(0, min(1, t.Num/scale)))
		}
		return c, nil
	}
	if v.Kind != syntax.Ident && v.Kind != syntax.Hash && v.Kind != syntax.EOF {
		return c, fmt.Errorf("expected a color, got %q", v.CSS())
	}
	// Layout resolves colors on every pass, so this path must not allocate.
	// Hex digits decode in either case; only names need lowering.
	raw := v.Str
	if v.Kind != syntax.Hash {
		raw = syntax.ASCIILower(raw)
	}
	switch raw {
	case "currentcolor":
		c.Current = true
		return c, nil
	case "transparent":
		return c, nil
	}
	if s, ok := ColorMap[raw]; ok {
		raw = s
	}
	if !strings.HasPrefix(raw, "#") {
		return c, fmt.Errorf("invalid color %q", v.CSS())
	}
	raw = raw[1:]
	var digits [8]byte
	n := len(raw)
	switch n {
	case 3, 4:
		for i := range n {
			digits[2*i], digits[2*i+1] = raw[i], raw[i]
		}
		n *= 2
	case 6, 8:
		copy(digits[:], raw)
	default:
		return c, fmt.Errorf("invalid hex color %q", v.CSS())
	}
	var rgba = [4]byte{0, 0, 0, 255}
	if _, err := hex.Decode(rgba[:], digits[:n]); err != nil {
		return c, err
	}
	for i, n := range rgba {
		c.RGBA[i] = float32(n) / 255
	}
	return c, nil
}

type Shadow struct {
	X, Y, Blur, Spread Value
	Color              Color
	Inset              bool
}

func (values Values) Shadows() ([]Shadow, error) {
	switch values.Keyword() {
	case "none", "unset", "initial":
		return nil, nil
	}
	members := values.Groups()
	if len(members) > 4096 {
		return nil, fmt.Errorf("shadow list exceeds 4096 entries")
	}
	result := make([]Shadow, 0, len(members))
	for _, member := range members {
		s := Shadow{Color: Color{Current: true}}
		var lengths []Value
		var hasColor bool
		for _, v := range member {
			switch {
			case v.Str == "inset" && !s.Inset:
				s.Inset = true
			case v.IsLength() && v.Kind != syntax.Percentage:
				lengths = append(lengths, v)
			default:
				color, err := v.Color()
				if err != nil || hasColor {
					return nil, fmt.Errorf("invalid shadow token %q", v.CSS())
				}
				s.Color = color
				hasColor = true
			}
		}
		if len(lengths) < 2 || len(lengths) > 4 {
			return nil, fmt.Errorf("shadow requires two to four lengths")
		}
		s.X, s.Y = lengths[0], lengths[1]
		if len(lengths) > 2 {
			s.Blur = lengths[2]
		}
		if len(lengths) > 3 {
			s.Spread = lengths[3]
		}
		result = append(result, s)
	}
	return result, nil
}

type GradientStop struct {
	At    float64
	Color Color
}
type Gradient struct {
	Degrees float64
	Stops   []GradientStop
}

func (v Value) LinearGradient() (Gradient, error) {
	g := Gradient{Degrees: 180}
	if !v.IsFunction() || v.Str != "linear-gradient" {
		return g, fmt.Errorf("expected linear-gradient")
	}
	members := v.Children.Groups()
	if len(members) > 0 && len(members[0]) == 1 && members[0][0].Unit == "deg" {
		g.Degrees = members[0][0].Num
		members = members[1:]
	}
	if len(members) < 2 {
		return g, fmt.Errorf("gradient requires at least two stops")
	}
	for _, m := range members {
		if len(m) < 1 || len(m) > 2 {
			return g, fmt.Errorf("invalid gradient stop")
		}
		color, err := m[0].Color()
		if err != nil {
			return g, err
		}
		at := math.NaN()
		if len(m) == 2 {
			if m[1].Kind != syntax.Percentage {
				return g, fmt.Errorf("expected stop percentage")
			}
			at = m[1].Num / 100
		}
		g.Stops = append(g.Stops, GradientStop{at, color})
	}
	last := len(g.Stops) - 1
	if math.IsNaN(g.Stops[0].At) {
		g.Stops[0].At = 0
	}
	if math.IsNaN(g.Stops[last].At) {
		g.Stops[last].At = 1
	}
	start := 0
	for i := 1; i <= last; i++ {
		if math.IsNaN(g.Stops[i].At) {
			continue
		}
		a, b := g.Stops[start].At, max(g.Stops[start].At, g.Stops[i].At)
		for j := start + 1; j <= i; j++ {
			g.Stops[j].At = a + (b-a)*float64(j-start)/float64(i-start)
		}
		start = i
	}
	return g, nil
}

type Transform struct {
	Scale, Translation [2]float32
	Matrix             Affine
}

func (values Values) Transform(ctx LengthContext, size [2]float32) (Transform, error) {
	var m Affine
	if len(values) == 1 && values[0].Str == "matrix" && len(values[0].Children) == 6 {
		for i, v := range values[0].Children {
			if v.Kind != syntax.Number {
				return Transform{}, fmt.Errorf("invalid matrix")
			}
			m[i] = v.Num
		}
	} else {
		list, err := values.TransformList()
		if err != nil {
			return Transform{}, err
		}
		m = list.Matrix(ctx, size)
	}
	return Transform{Scale: [2]float32{float32(m[0]), float32(m[3])}, Translation: [2]float32{float32(m[4]), float32(m[5])}, Matrix: m}, nil
}
