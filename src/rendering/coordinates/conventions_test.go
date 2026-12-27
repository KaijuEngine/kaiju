// Copyright (c) 2015-present Brent Farris. MIT License.

package coordinates

import "testing"

func TestDirect3DRasterConvention(t *testing.T) {
	if Direct3DViewport(973, 613) != [6]float32{0, 0, 973, 613, 0, 1} {
		t.Fatal("viewport dimensions or depth changed")
	}
	for _, ccw := range []bool{false, true} {
		if Direct3DFrontCCW(ccw, false) != ccw || Direct3DFrontCCW(ccw, true) == ccw {
			t.Fatal("incorrect winding")
		}
	}
}
