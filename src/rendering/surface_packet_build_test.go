//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"encoding/json"
	"kaijuengine.com/rendering/gi/charts"
	"os"
	"testing"
	"time"
)

// Run the same runtime geometry builder offline without blocking a window.
func TestBuildCompressedGeometry(t *testing.T) {
	path := os.Getenv("KAIJU_GI_PLACEMENTS")
	if path == "" {
		t.Skip("requires placement export from the ordinary player")
	}
	defer reportPiecePreparation(time.Now())
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var parts []charts.Placement
	if err = json.Unmarshal(raw, &parts); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, p := range parts {
		count += len(p.Indices) / 3
	}
	prep := piecePreparation{compressed: true}
	defer prep.close()
	if err = prep.open(parts, os.Getenv("KAIJU_GI_PREPARE"), "", ""); err != nil || prep.writer == nil {
		t.Fatal("need new absolute output", err)
	}
	a, l, err := prep.atlas(parts, count, true)
	if err != nil || a.Unrepresented != 0 {
		t.Fatal("atlas", err, a.Unrepresented)
	}
	basis, err := prep.basis(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("geometry=%x objects=%d faces=%d basis=%d taps=%d", pieceGeometryKey(parts), len(parts), count, len(basis), len(a.Taps))
	if err = prep.compressedRows(parts, l, &a, basis, len(a.Taps), nil); err != nil {
		t.Fatal(err)
	}
}
