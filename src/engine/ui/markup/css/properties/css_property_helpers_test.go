/******************************************************************************/
/* css_property_helpers_test.go                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"testing"

	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/matrix"
)

func TestPaintColor(t *testing.T) {
	for _, tc := range []struct {
		source string
		want   matrix.Color
	}{
		{"rgb(255,0,0)", matrix.Color{1, 0, 0, 1}},
		{"rgba(12,14,18,1)", matrix.ColorFromColor8(matrix.NewColor8(12, 14, 18, 255))},
		{"red", matrix.Color{1, 0, 0, 1}},
		{"currentColor", matrix.Color{0, 1, 0, 1}},
	} {
		got, err := paintColor(style.ParseValues(tc.source)[0], matrix.Color{0, 1, 0, 1})
		if err != nil || got != tc.want {
			t.Errorf("%s = %v, %v; want %v", tc.source, got, err, tc.want)
		}
	}
}
