// Copyright (c) 2015-present Brent Farris. MIT License.
//go:build gireference && surfacegi && !android

package charts

import (
	"os"
	"testing"
)

func TestConformCapacity(t *testing.T) {
	if os.Getenv("KAIJU_GI_FLUX") != "4" {
		t.Skip("requires separated textured geometry")
	}
	x := newTexturedIntervalFixture(t)
	x.read(t, os.Getenv("KAIJU_GI_TEXTURED_INTERVAL"))
	l, err := BuildCompact(x.parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	a, err := BuildSeparatedPieceAtlas(x.parts, l)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.PrepareFans(x.parts, l, nil, nil); err != nil {
		t.Fatal(err)
	}
	a.shared = nil
	a.Queries = a.Queries[len(a.Queries)-a.nFan:]
	a.Taps = a.Taps[len(a.Taps)-a.nFan:]
	basis, err := BuildPieceDonors(x.parts, l, 16384)
	if err != nil {
		t.Fatal(err)
	}
	_, words, err := BuildFluxRows(x.parts, l, &a, basis, nil)
	if err != nil {
		t.Fatal(err)
	}
	count := len(words) + len(x.words)
	t.Logf("additional=%d new=%d total=%d limit=%d", a.nFan, len(words), count, MaxFluxWords)
	if count > MaxFluxWords {
		t.Fatal("conforming word limit")
	}
}
