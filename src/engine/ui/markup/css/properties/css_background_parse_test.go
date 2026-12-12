/******************************************************************************/
/* css_background_parse_test.go                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"testing"

	"kaijuengine.com/engine/ui/markup/css/style"
)

func parseValues(t *testing.T, css string) style.Values {
	t.Helper()
	s := style.StyleSheet{}
	s.Add(css, style.OriginAuthor, "")
	var vals style.Values
	for _, g := range s.Groups {
		for _, r := range g.Rules {
			if r.Property == "background" {
				vals = r.Values
			}
		}
	}
	if vals == nil {
		t.Fatalf("no background rule parsed from %q", css)
	}
	return vals
}

func TestShorthandTokenization(t *testing.T) {
	vals := parseValues(t, `#iconA { background: url("input_atlas.png") -128px -64px / 256px 256px no-repeat; }`)
	for i, v := range vals {
		t.Logf("value[%d]: Str=%q Num=%g Children=%v", i, v.Str, v.Num, v.Children)
	}
}

func TestShorthandInFullStylesheet(t *testing.T) {
	// Mirror of the atlas test page's CSS (the shorthand rules come after
	// other rules, exercising the parser's state machine across rules).
	css := `
        .icon32 {
            position: absolute;
            width: 32px;
            height: 32px;
        }
        #iconA { left: 200px; top: 48px; background: url("input_atlas.png") -128px -64px / 256px 256px no-repeat; }
        #iconB { left: 248px; top: 48px; background: url("input_atlas.png") -160px 0 / 256px 256px no-repeat; }
`
	s := style.StyleSheet{}
	s.Add(css, style.OriginAuthor, "")
	for _, g := range s.Groups {
		for _, r := range g.Rules {
			if r.Property != "background" {
				continue
			}
			t.Logf("rule values:")
			for i, v := range r.Values {
				t.Logf("  value[%d]: Str=%q Num=%g", i, v.Str, v.Num)
			}
		}
	}
}
