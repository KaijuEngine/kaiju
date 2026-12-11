/******************************************************************************/
/* css_user_select_test.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"testing"

	"kaijuengine.com/engine/ui/markup/css/style"
)

func TestUserSelectEnabled(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		values  style.Values
		want    bool
		wantErr bool
	}{
		{"text enables selection", style.Values{{Str: "text"}}, true, false},
		{"all enables selection", style.Values{{Str: "all"}}, true, false},
		{"none disables selection", style.Values{{Str: "none"}}, false, false},
		{"auto resolves to off", style.Values{{Str: "auto"}}, false, false},
		{"initial resolves to off", style.Values{{Str: "initial"}}, false, false},
		{"unset resolves to off", style.Values{{Str: "unset"}}, false, false},
		{"no values is an error", nil, false, true},
		{"multiple values is an error", style.Values{{Str: "text"}, {Str: "none"}}, false, true},
		{"unknown value is an error", style.Values{{Str: "maybe"}}, false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := userSelectEnabled(c.values)
			if c.wantErr {
				if err == nil {
					t.Fatalf("userSelectEnabled(%v) expected an error, got %v", c.values, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("userSelectEnabled(%v) unexpected error: %v", c.values, err)
			}
			if got != c.want {
				t.Fatalf("userSelectEnabled(%v) = %v, want %v", c.values, got, c.want)
			}
		})
	}
}
