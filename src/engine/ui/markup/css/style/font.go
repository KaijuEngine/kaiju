package style

import (
	"errors"
	"fmt"
	"strings"

	"kaijuengine.com/engine/ui/markup/css/syntax"
)

var (
	fontStyleValues = map[string]struct{}{
		"italic":  {},
		"oblique": {},
	}
	fontVariantValues = map[string]struct{}{
		"small-caps": {},
	}
	fontWeightValues = map[string]struct{}{
		"bold":    {},
		"bolder":  {},
		"lighter": {},
		"100":     {},
		"200":     {},
		"300":     {},
		"400":     {},
		"500":     {},
		"600":     {},
		"700":     {},
		"800":     {},
		"900":     {},
	}
	fontStretchValues = map[string]struct{}{
		"ultra-condensed": {},
		"extra-condensed": {},
		"condensed":       {},
		"semi-condensed":  {},
		"semi-expanded":   {},
		"expanded":        {},
		"extra-expanded":  {},
		"ultra-expanded":  {},
	}
	fontSizeKeywords = map[string]struct{}{
		"xx-small": {},
		"x-small":  {},
		"small":    {},
		"medium":   {},
		"large":    {},
		"x-large":  {},
		"xx-large": {},
		"smaller":  {},
		"larger":   {},
	}
	fontSizeKeywordLengths = map[string]Value{
		"xx-small": ParseValues("9px")[0],
		"x-small":  ParseValues("10px")[0],
		"small":    ParseValues("13px")[0],
		"medium":   ParseValues("16px")[0],
		"large":    ParseValues("18px")[0],
		"x-large":  ParseValues("24px")[0],
		"xx-large": ParseValues("32px")[0],
		"smaller":  ParseValues("0.8em")[0],
		"larger":   ParseValues("1.2em")[0],
	}
)

type Font struct {
	Style     string
	Weight    string
	Size      Value
	Line      Value
	Family    Values
	HasLine   bool
	HasSize   bool
	HasFamily bool
}

func isFontSizeToken(v Value) bool {
	_, keyword := fontSizeKeywords[v.Str]
	return keyword || v.IsLength()
}

func isFontLineHeightToken(v Value) bool {
	str := strings.TrimSpace(v.Str)
	if str == "" || str == "/" {
		return false
	}
	if str == "normal" {
		return true
	}
	return v.Kind == syntax.Number || isFontSizeToken(v)
}

func isFontNormalToken(v Value) bool {
	return strings.TrimSpace(v.Str) == "normal"
}

func fontSizeValue(v Value) Value {
	if size, ok := fontSizeKeywordLengths[strings.TrimSpace(v.Str)]; ok {
		return size
	}
	return v
}

func (values Values) Font() (Font, error) {
	out := Font{
		Style:  "normal",
		Weight: "normal",
	}
	if len(values) == 0 {
		return out, errors.New("font requires values")
	}
	for i := 0; i < len(values); i++ {
		str := strings.TrimSpace(values[i].Str)
		if isFontSizeToken(values[i]) {
			out.Size = fontSizeValue(values[i])
			out.HasSize = true
			i++
			if i < len(values) && strings.TrimSpace(values[i].Str) == "/" {
				i++
				if i >= len(values) || !isFontLineHeightToken(values[i]) {
					return out, errors.New("font line-height requires a value after /")
				}
				out.Line = values[i]
				out.HasLine = true
				i++
			}
			if i >= len(values) {
				return out, errors.New("font requires a font-family after font-size")
			}
			out.Family = values[i:len(values):len(values)]
			out.HasFamily = true
			break
		}
		if isFontNormalToken(values[i]) {
			continue
		}
		if _, ok := fontStyleValues[str]; ok {
			out.Style = str
			continue
		}
		if _, ok := fontVariantValues[str]; ok {
			continue
		}
		if _, ok := fontWeightValues[str]; ok {
			out.Weight = str
			continue
		}
		if _, ok := fontStretchValues[str]; ok {
			continue
		}
		return out, fmt.Errorf("unexpected font shorthand token before font-size: %s", str)
	}
	if !out.HasSize {
		return out, errors.New("font requires a font-size")
	}
	if !out.HasFamily {
		return out, errors.New("font requires a font-family")
	}
	return out, nil
}

func (v Value) FontSizeLength() (Length, error) { return fontSizeValue(v).Length() }

// FontSize resolves em and percentages against the parent for this property.
func (v Value) FontSize(c LengthContext) float32 {
	switch v.Str {
	case "", "inherit", "unset":
		return c.ParentFontSize
	case "initial", "medium":
		return 16 * c.pixelScale()
	case "smaller":
		return c.ParentFontSize * .8
	case "larger":
		return c.ParentFontSize * 1.2
	}
	if k, ok := fontSizeKeywordLengths[v.Str]; ok {
		v = k
	}
	c.FontSize = c.ParentFontSize
	c.PercentBasis = c.ParentFontSize
	n, err := v.ResolveLength(c)
	if err != nil || n < 0 && !v.IsFunction() {
		return c.ParentFontSize
	}
	return max(0, n)
}
