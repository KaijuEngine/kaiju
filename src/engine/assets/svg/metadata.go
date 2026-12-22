package svg

import (
	"encoding/xml"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"kaijuengine.com/matrix"
)

// Metadata describes the root attributes as authored, before applying CSS
// or a viewport. Absent and auto lengths have no value. A unitless length
// has an empty unit. ViewBox contains min-x, min-y, width and height.
type Metadata struct {
	Width, Height         matrix.Float
	WidthUnit, HeightUnit string
	HasWidth, HasHeight   bool
	ViewBox               matrix.Vec4
	HasViewBox            bool
}

func (m *Metadata) read(attrs []xml.Attr) error {
	for _, a := range attrs {
		if a.Name.Space != "" {
			continue
		}
		value := strings.TrimSpace(a.Value)
		var err error
		switch a.Name.Local {
		case "width":
			m.Width, m.WidthUnit, m.HasWidth, err = length(value)
		case "height":
			m.Height, m.HeightUnit, m.HasHeight, err = length(value)
		case "viewBox":
			m.ViewBox, err = viewBox(value)
			m.HasViewBox = err == nil
		}
		if err != nil {
			return fmt.Errorf("invalid %s: %w", a.Name.Local, err)
		}
	}
	return nil
}

// SVG numbers use decimal notation (optionally with an exponent). Go's
// ParseFloat alone would also accept NaNs, infinities and hex literals.
var decimal = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?`)

func number(s string) (matrix.Float, string, error) {
	text := decimal.FindString(s)
	v, err := strconv.ParseFloat(text, matrix.FloatBits)
	if err != nil {
		return 0, "", errors.New("expected a finite decimal number")
	}
	return matrix.Float(v), s[len(text):], nil
}

func length(s string) (matrix.Float, string, bool, error) {
	if strings.EqualFold(s, "auto") {
		return 0, "", false, nil
	}
	n, unit, err := number(s)
	if err != nil {
		return 0, "", false, err
	}
	if n < 0 {
		return 0, "", false, errors.New("negative length")
	}
	switch strings.ToLower(unit) {
	case "", "%", "px", "cm", "mm", "q", "in", "pc", "pt", "em", "ex", "ch", "rem", "vw", "vh", "vmin", "vmax":
		return n, unit, true, nil
	}
	return 0, "", false, errors.New("invalid length unit")
}

func viewBox(s string) (matrix.Vec4, error) {
	var box matrix.Vec4
	for i := range box {
		if i > 0 {
			next := strings.TrimLeft(s, " \r\n\t")
			if strings.HasPrefix(next, ",") {
				next = strings.TrimLeft(next[1:], " \r\n\t")
			} else if next == s {
				return box, errors.New("expected four comma or space separated numbers")
			}
			s = next
		}
		var err error
		box[i], s, err = number(s)
		if err != nil {
			return box, err
		}
	}
	if s != "" || box[2] < 0 || box[3] < 0 {
		return box, errors.New("expected min-x, min-y and non-negative width and height")
	}
	return box, nil
}
