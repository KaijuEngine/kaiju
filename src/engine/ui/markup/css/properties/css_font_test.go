/******************************************************************************/
/* css_font_test.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"testing"

	"kaijuengine.com/engine/ui/markup/css/style"
)

func TestParseFontShorthandFull(t *testing.T) {
	values := style.ParseValues("italic small-caps bold 24px / 120% 'OpenSans-Regular'")
	got, err := values.Font()
	if err != nil {
		t.Fatalf("parseFontShorthand returned error: %v", err)
	}
	if got.Style != "italic" {
		t.Fatalf("style = %q, want italic", got.Style)
	}
	if got.Weight != "bold" {
		t.Fatalf("weight = %q, want bold", got.Weight)
	}
	if got.Size.Str != "24px" {
		t.Fatalf("size = %q, want 24px", got.Size.Str)
	}
	if !got.HasLine || got.Line.Str != "120%" {
		t.Fatalf("line = (%v, %q), want present 120%%", got.HasLine, got.Line.Str)
	}
	if len(got.Family) != 1 || got.Family[0].Str != "OpenSans-Regular" {
		t.Fatalf("family = %#v, want OpenSans-Regular", got.Family)
	}
}

func TestParseFontShorthandDefaultsStyleAndWeight(t *testing.T) {
	values := style.ParseValues("18px 'OpenSans-Regular'")
	got, err := values.Font()
	if err != nil {
		t.Fatalf("parseFontShorthand returned error: %v", err)
	}
	if got.Style != "normal" {
		t.Fatalf("style = %q, want normal", got.Style)
	}
	if got.Weight != "normal" {
		t.Fatalf("weight = %q, want normal", got.Weight)
	}
}

func TestParseFontShorthandRequiresSizeAndFamily(t *testing.T) {
	tests := []style.Values{
		{{Str: "bold"}, {Str: "'OpenSans-Regular'"}},
		{{Str: "bold"}, {Str: "18px", Num: 18}},
	}
	for _, values := range tests {
		if _, err := values.Font(); err == nil {
			t.Fatalf("parseFontShorthand(%#v) expected error", values)
		}
	}
}
