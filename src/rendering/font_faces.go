/******************************************************************************/
/* font_faces.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import "strings"

type FontFace string

const (
	FontBold            = FontFace("OpenSans-Bold")
	FontBoldItalic      = FontFace("OpenSans-BoldItalic")
	FontExtraBold       = FontFace("OpenSans-ExtraBold")
	FontExtraBoldItalic = FontFace("OpenSans-ExtraBoldItalic")
	FontItalic          = FontFace("OpenSans-Italic")
	FontLight           = FontFace("OpenSans-Light")
	FontLightItalic     = FontFace("OpenSans-LightItalic")
	FontRegular         = FontFace("OpenSans-Regular")
	FontSemiBold        = FontFace("OpenSans-SemiBold")
	FontSemiBoldItalic  = FontFace("OpenSans-SemiBoldItalic")
	FontMono            = FontFace("JetBrainsMono-Regular")
)

func (f FontFace) IsBold() bool {
	return strings.Contains(string(f), "Bold")
}

func (f FontFace) IsExtraBold() bool {
	return strings.Contains(string(f), "ExtraBold")
}

func (f FontFace) IsItalic() bool {
	return strings.Contains(string(f), "Italic")
}

func (f FontFace) AsBold() FontFace {
	if f.IsItalic() {
		return f.withStyle("-BoldItalic")
	}
	return f.withStyle("-Bold")
}

func (f FontFace) AsExtraBold() FontFace {
	if f.IsItalic() {
		return f.withStyle("-ExtraBoldItalic")
	}
	return f.withStyle("-ExtraBold")
}

func (f FontFace) AsLight() FontFace {
	if f.IsItalic() {
		return f.withStyle("-LightItalic")
	}
	return f.withStyle("-Light")
}

func (f FontFace) AsMedium() FontFace {
	if f.IsItalic() {
		return f.withStyle("-MediumItalic")
	}
	return f.withStyle("-Medium")
}

func (f FontFace) AsSemiBold() FontFace {
	if f.IsItalic() {
		return f.withStyle("-SemiBoldItalic")
	}
	return f.withStyle("-SemiBold")
}

func (f FontFace) AsItalic() FontFace {
	return f.withItalic(true)
}

func (f FontFace) RemoveBold() FontFace {
	if f.IsItalic() {
		return f.withStyle("-Italic")
	}
	return f.AsRegular()
}

func (f FontFace) RemoveItalic() FontFace {
	return f.withItalic(false)
}

// Keep the weight when style is applied after weight. IsBold also matches
// SemiBold and ExtraBold, which each have their own hinted italic face.
func (f FontFace) withItalic(italic bool) FontFace {
	_, style, _ := strings.Cut(string(f), "-")
	for _, pair := range [...]struct{ upright, italic string }{
		{"-Light", "-LightItalic"}, {"-Medium", "-MediumItalic"},
		{"-SemiBold", "-SemiBoldItalic"}, {"-Bold", "-BoldItalic"},
		{"-ExtraBold", "-ExtraBoldItalic"},
	} {
		if style != pair.upright[1:] && style != pair.italic[1:] {
			continue
		}
		if italic {
			return f.withStyle(pair.italic)
		}
		return f.withStyle(pair.upright)
	}
	if italic {
		return f.withStyle("-Italic")
	}
	return f.AsRegular()
}

func (f FontFace) AsRegular() FontFace {
	return f.withStyle("-Regular")
}

func (f FontFace) Base() FontFace {
	base, _, _ := strings.Cut(string(f), "-")
	return FontFace(base)
}

func (f FontFace) string() string { return string(f) }

// builtInFaces are the faces withStyle can return without building a name.
var builtInFaces = [...]FontFace{
	FontBold, FontBoldItalic, FontExtraBold, FontExtraBoldItalic, FontItalic,
	FontLight, FontLightItalic, FontRegular, FontSemiBold, FontSemiBoldItalic,
	FontMono,
}

// withStyle returns the face of f's family named with style, such as
// "-Bold". CSS sets the weight and style of text on every restyle, mostly to
// what they already are, so f itself or a built-in face is returned when it
// is the one named, and only other faces build a new name.
func (f FontFace) withStyle(style string) FontFace {
	base := string(f.Base())
	if isStyledFace(f, base, style) {
		return f
	}
	for _, face := range builtInFaces {
		if isStyledFace(face, base, style) {
			return face
		}
	}
	return FontFace(base + style)
}

// isStyledFace reports whether face is named base followed by style.
func isStyledFace(face FontFace, base, style string) bool {
	name := string(face)
	return len(name) == len(base)+len(style) &&
		strings.HasPrefix(name, base) && strings.HasSuffix(name, style)
}
