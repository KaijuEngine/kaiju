//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"testing"

	"kaijuengine.com/rendering/gi/firsthit"
)

func exposedBasis(t *testing.T, parts []Placement, l Layout, limit int, cover bool) []firsthit.Query {
	out, stats, err := allocatePieceDonors(parts, l, limit, cover)
	if err != nil {
		t.Fatal(err)
	}
	if cover {
		t.Logf("required %d of %d", stats.required, limit)
	}
	t.Logf("exterior %d polygons %.4f m2 -> %d points on %d faces, omitted %.4f m2", stats.polygons, stats.area, len(out), stats.faces, stats.skipped)
	return out
}
