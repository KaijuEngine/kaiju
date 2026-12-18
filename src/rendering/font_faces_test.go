/******************************************************************************/
/* font_faces_test.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import "testing"

func TestFontFaceStyleDetection(t *testing.T) {
	cases := []struct {
		face      FontFace
		bold      bool
		extraBold bool
		italic    bool
	}{
		{FontRegular, false, false, false},
		{FontBold, true, false, false},
		{FontBoldItalic, true, false, true},
		{FontExtraBold, true, true, false},
		{FontExtraBoldItalic, true, true, true},
		{FontItalic, false, false, true},
		{FontLightItalic, false, false, true},
		{FontSemiBold, true, false, false},
	}
	for _, c := range cases {
		if c.face.IsBold() != c.bold {
			t.Fatalf("%s IsBold = %v, want %v", c.face, c.face.IsBold(), c.bold)
		}
		if c.face.IsExtraBold() != c.extraBold {
			t.Fatalf("%s IsExtraBold = %v, want %v", c.face, c.face.IsExtraBold(), c.extraBold)
		}
		if c.face.IsItalic() != c.italic {
			t.Fatalf("%s IsItalic = %v, want %v", c.face, c.face.IsItalic(), c.italic)
		}
	}
}

func TestFontFaceStyleConversions(t *testing.T) {
	if got := FontRegular.AsBold(); got != FontBold {
		t.Fatalf("AsBold = %s, want %s", got, FontBold)
	}
	if got := FontItalic.AsBold(); got != FontBoldItalic {
		t.Fatalf("italic AsBold = %s, want %s", got, FontBoldItalic)
	}
	if got := FontRegular.AsExtraBold(); got != FontExtraBold {
		t.Fatalf("AsExtraBold = %s, want %s", got, FontExtraBold)
	}
	if got := FontItalic.AsExtraBold(); got != FontExtraBoldItalic {
		t.Fatalf("italic AsExtraBold = %s, want %s", got, FontExtraBoldItalic)
	}
	if got := FontRegular.AsLight(); got != FontLight {
		t.Fatalf("AsLight = %s, want %s", got, FontLight)
	}
	if got := FontItalic.AsLight(); got != FontLightItalic {
		t.Fatalf("italic AsLight = %s, want %s", got, FontLightItalic)
	}
	if got := FontRegular.AsMedium(); got != FontFace("OpenSans-Medium") {
		t.Fatalf("AsMedium = %s", got)
	}
	if got := FontItalic.AsMedium(); got != FontFace("OpenSans-MediumItalic") {
		t.Fatalf("italic AsMedium = %s", got)
	}
	if got := FontRegular.AsSemiBold(); got != FontSemiBold {
		t.Fatalf("AsSemiBold = %s, want %s", got, FontSemiBold)
	}
	if got := FontItalic.AsSemiBold(); got != FontSemiBoldItalic {
		t.Fatalf("italic AsSemiBold = %s, want %s", got, FontSemiBoldItalic)
	}
	if got := FontRegular.AsItalic(); got != FontItalic {
		t.Fatalf("AsItalic = %s, want %s", got, FontItalic)
	}
	if got := FontBold.AsItalic(); got != FontBoldItalic {
		t.Fatalf("bold AsItalic = %s, want %s", got, FontBoldItalic)
	}
	if got := FontBold.AsRegular(); got != FontRegular {
		t.Fatalf("AsRegular = %s, want %s", got, FontRegular)
	}
}

func TestFontFaceStyleRemoval(t *testing.T) {
	if got := FontBold.RemoveBold(); got != FontRegular {
		t.Fatalf("RemoveBold = %s, want %s", got, FontRegular)
	}
	if got := FontBoldItalic.RemoveBold(); got != FontItalic {
		t.Fatalf("bold italic RemoveBold = %s, want %s", got, FontItalic)
	}
	if got := FontItalic.RemoveItalic(); got != FontRegular {
		t.Fatalf("RemoveItalic = %s, want %s", got, FontRegular)
	}
	if got := FontBoldItalic.RemoveItalic(); got != FontBold {
		t.Fatalf("bold italic RemoveItalic = %s, want %s", got, FontBold)
	}
}

func TestItalicPreservesWeight(t *testing.T) {
	for upright, italic := range map[FontFace]FontFace{
		FontLight: FontLightItalic, FontRegular: FontItalic, FontSemiBold: FontSemiBoldItalic,
		FontBold: FontBoldItalic, FontExtraBold: FontExtraBoldItalic,
	} {
		for _, face := range []FontFace{upright, italic} {
			if face.AsItalic() != italic || face.RemoveItalic() != upright {
				t.Errorf("changing italic on %s selected %s / %s", face, face.AsItalic(), face.RemoveItalic())
			}
		}
	}
}

func TestFontFaceBase(t *testing.T) {
	if got := FontBoldItalic.Base(); got != FontFace("OpenSans") {
		t.Fatalf("Base = %s, want OpenSans", got)
	}
	if got := FontFace("CustomFamily-HeavyItalic").Base(); got != FontFace("CustomFamily") {
		t.Fatalf("custom Base = %s, want CustomFamily", got)
	}
}

func TestFontMonoBase(t *testing.T) {
	if got := FontMono.Base(); got != FontFace("JetBrainsMono") {
		t.Fatalf("FontMono.Base = %s, want JetBrainsMono", got)
	}
	if FontMono.IsBold() {
		t.Fatalf("FontMono.IsBold = true, want false")
	}
	if FontMono.IsItalic() {
		t.Fatalf("FontMono.IsItalic = true, want false")
	}
	if got := string(FontMono); got != "JetBrainsMono-Regular" {
		t.Fatalf("FontMono = %s, want JetBrainsMono-Regular", got)
	}
}
