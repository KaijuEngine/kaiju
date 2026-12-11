/******************************************************************************/
/* parser_test.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package css

import (
	"slices"
	"testing"

	"kaijuengine.com/engine/ui/markup/css/style"
)

func TestCascadeShorthandOverrides(t *testing.T) {
	for _, tc := range []struct{ in, want []string }{
		{[]string{"margin-bottom", "margin"}, []string{"margin"}},
		{[]string{"margin", "margin-bottom"}, []string{"margin", "margin-bottom"}},
		{[]string{"padding-top", "padding-right", "padding"}, []string{"padding"}},
	} {
		var rules []style.Rule
		for _, p := range tc.in {
			rules = append(rules, style.Rule{Property: p})
		}
		var got []string
		for _, r := range style.Cascade(rules) {
			got = append(got, r.Property)
		}
		if !slices.Equal(got, tc.want) {
			t.Fatalf("%v -> %v, want %v", tc.in, got, tc.want)
		}
	}
}
