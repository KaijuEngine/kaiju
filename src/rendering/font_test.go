/******************************************************************************/
/* font_test.go                                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import "testing"

func TestOverflowWrap(t *testing.T) {
	cache := new(FontCache)
	font := fontBin{letters: map[rune]fontBinChar{invalidRuneProxy: {advance: 1}}}
	for _, tc := range []struct {
		text           string
		width, spacing float32
		breakWords     bool
		want           int
	}{
		{"a/b/c", 3, 0, false, 5},
		{"a/b/c", 3, 0, true, 3},
		{"a/b/c", 3, 1, true, 2},
		{"a/b/c", .5, 0, true, 1},
		{"a b/c", 4, 0, true, 2},
		{"a\nb/c", 4, 0, true, 2},
	} {
		if got := cache.charCountInWidth(font, []rune(tc.text), tc.width, 1, tc.spacing, tc.breakWords); got != tc.want {
			t.Errorf("line length %+v = %d", tc, got)
		}
	}
}

func TestMSDFAtlasPxRangeMatchesGeneratedFonts(t *testing.T) {
	got := msdfAtlasPxRange()
	if got.X() != distanceFieldRange || got.Y() != distanceFieldRange {
		t.Fatalf("msdfAtlasPxRange = %v, want %v on both axes", got, distanceFieldRange)
	}
}
