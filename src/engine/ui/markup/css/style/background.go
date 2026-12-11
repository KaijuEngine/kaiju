package style

import (
	"fmt"

	"kaijuengine.com/engine/ui/markup/css/syntax"
)

// Background holds the supported components of a single background layer.
type Background struct{ Image, Color, Position, Size Values }

func (v Values) Background() (Background, error) {
	var b Background
	if len(v) == 0 {
		return b, fmt.Errorf("empty background")
	}
	if k := v.Keyword(); k == "inherit" || k == "initial" || k == "unset" {
		b.Color = v
		return b, nil
	}
	size := false
	for i, t := range v {
		one := v[i : i+1 : i+1]
		switch {
		case t.Kind == syntax.Delim && t.Str == "/":
			if size || len(b.Position) == 0 {
				return b, fmt.Errorf("unexpected background size delimiter")
			}
			size = true
		case t.Kind == syntax.URL || t.IsFunction() && (t.Str == "url" || t.Str == "linear-gradient") || one.Keyword() == "none":
			if len(b.Image) != 0 {
				return b, fmt.Errorf("multiple images in background layer")
			}
			b.Image = one
		case t.IsLength():
			if size {
				b.Size = append(b.Size, t)
			} else {
				b.Position = append(b.Position, t)
			}
		default:
			switch syntax.ASCIILower(t.Str) {
			case "repeat", "no-repeat", "repeat-x", "repeat-y", "round", "space", "scroll", "fixed", "local", "border-box", "padding-box", "content-box", "text":
			case "left", "right", "top", "bottom", "center":
				if size {
					return b, fmt.Errorf("position after background size delimiter")
				}
				b.Position = append(b.Position, t)
			case "contain", "cover", "auto":
				if !size {
					return b, fmt.Errorf("background size requires /")
				}
				b.Size = append(b.Size, t)
			default:
				if _, err := t.Color(); err != nil || len(b.Color) != 0 {
					return b, fmt.Errorf("invalid background component %q", t.CSS())
				}
				b.Color = one
			}
		}
	}
	if len(b.Position) > 2 || len(b.Size) > 2 || size && len(b.Size) == 0 {
		return b, fmt.Errorf("invalid background position or size")
	}
	return b, nil
}

// BGDimKind identifies how a CSS background dimension is specified.
type BGDimKind uint8

const (
	// BGDimAuto is `auto`: the natural texture dimension (or the aspect
	// preserving dimension when the other axis is definite).
	BGDimAuto BGDimKind = iota
	// BGDimLength is a resolved CSS length in pixels (may be negative).
	BGDimLength
	// BGDimPercent is a CSS percentage as a fraction (0.5 = 50%). For
	// background-size it is a fraction of the element's dimension; for
	// background-position it follows the CSS rule "align the image's p%
	// point with the area's p% point".
	BGDimPercent
	// BGDimContain scales the image so it fits entirely inside the element
	// (background-size: contain).
	BGDimContain
	// BGDimCover scales the image so it covers the element entirely
	// (background-size: cover).
	BGDimCover
)

// BGDim is one component of a CSS background-size or background-position.
type BGDim struct {
	Kind  BGDimKind
	Value float32
}

// BackgroundPairs computes each layer's two axes, retaining percentages
// until the image size and the painting area are available.
func (values Values) BackgroundPairs(size bool, ctx LengthContext) ([][2]BGDim, error) {
	var result [][2]BGDim
	for _, member := range values.Groups() {
		if len(member) < 1 || len(member) > 2 {
			return nil, fmt.Errorf("expected one or two background dimensions")
		}
		pair := [2]BGDim{{Kind: BGDimAuto}, {Kind: BGDimAuto}}
		if !size {
			pair[1] = BGDim{Kind: BGDimPercent, Value: .5}
		}
		for i, t := range member {
			d, err := t.BackgroundDimension(ctx)
			if err != nil {
				return nil, err
			}
			pair[i] = d
		}
		if size && len(member) == 1 && (pair[0].Kind == BGDimContain || pair[0].Kind == BGDimCover) {
			pair[1] = pair[0]
		}
		if !size && (member[0].Str == "top" || member[0].Str == "bottom" || len(member) == 2 && (member[1].Str == "left" || member[1].Str == "right")) {
			pair[0], pair[1] = pair[1], pair[0]
		}
		result = append(result, pair)
	}
	return result, nil
}
func (v Value) BackgroundDimension(c LengthContext) (BGDim, error) {
	switch v.Str {
	case "auto":
		return BGDim{Kind: BGDimAuto}, nil
	case "left", "top":
		return BGDim{Kind: BGDimPercent}, nil
	case "right", "bottom":
		return BGDim{Kind: BGDimPercent, Value: 1}, nil
	case "center":
		return BGDim{Kind: BGDimPercent, Value: .5}, nil
	case "contain":
		return BGDim{Kind: BGDimContain}, nil
	case "cover":
		return BGDim{Kind: BGDimCover}, nil
	}
	if v.Unit == "%" {
		return BGDim{Kind: BGDimPercent, Value: float32(v.Num / 100)}, nil
	}
	n, err := v.ResolveLength(c)
	return BGDim{Kind: BGDimLength, Value: n}, err
}
