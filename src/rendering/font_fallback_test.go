package rendering

import "testing"

func TestComposedDisplay(t *testing.T) {
	if got := displayRunes("Sa\u0303o Joa\u0303o"); got != "Sã\u200bo Joã\u200bo" {
		t.Fatal(got)
	}
	for _, s := range []string{"São João", "Niño", "Français", "Straße", "Città", "x\u0300"} {
		if displayRunes(s) != s {
			t.Fatal(s)
		}
	}
}

func TestAlternateAtlas(t *testing.T) {
	primary := fontBin{letters: map[rune]fontBinChar{'a': {advance: 2}, invalidRuneProxy: {advance: 3}},
		fallbacks: []fontBin{{atlasKey: "other", letters: map[rune]fontBinChar{'a': {advance: 7}, 'œ': {advance: 5}}}}}
	for _, tc := range []struct {
		r         rune
		advance   float32
		alternate bool
	}{{'a', 2, false}, {'œ', 5, true}, {'界', 3, false}} {
		ch, f := resolveGlyph(primary, tc.r)
		if ch.advance != tc.advance || (f != nil) != tc.alternate || findBinChar(primary, tc.r).advance != tc.advance {
			t.Errorf("metrics and atlas for %q: %v %v", tc.r, ch, f)
		}
	}
}
