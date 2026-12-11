package style

import "testing"

func TestNESValueCommas(t *testing.T) {
	s := StyleSheet{}
	s.Add(`.x{box-shadow:0 4px rgba(1,2,3,.3),4px 0 blue}`, OriginAuthor, "")
	got := s.Groups[0].Rules[0].ValueList()
	if len(got) != 2 || got[0] != `0 4px rgba(1,2,3,.3)` || got[1] != `4px 0 blue` {
		t.Fatalf("list boundaries lost: %#v", got)
	}
}

func TestNESImportantIsMetadata(t *testing.T) {
	s := StyleSheet{}
	s.Add(`[hidden]{display:none ! /* keep */ IMPORTANT}`, OriginAuthor, "")
	r := s.Groups[0].Rules[0]
	if !r.Important || r.RawValue != "none" || len(r.Values) != 1 || r.Values[0].Str != "none" {
		t.Fatalf("importance is not metadata: %#v", r)
	}
	c := r.Clone()
	if !c.Important || c.RawValue != r.RawValue {
		t.Fatalf("clone lost metadata: %#v", c)
	}
	g := Inline(`content:"!important";display:block!important`)
	if g[0].Important || !g[1].Important {
		t.Fatalf("string/inline importance: %#v", g)
	}
}

func TestNESRawValueRoundTrip(t *testing.T) {
	const value = `linear-gradient(45deg, transparent 25%, rgba(1,2,3,.3) 25%),linear-gradient(45deg,red 75%,blue 75%)`
	s := StyleSheet{}
	s.Add(`.x{background-image:`+value+`;top:calc(50% - 11px)}`, OriginAuthor, "")
	if got := s.Groups[0].Rules[0].RawValue; got != value {
		t.Fatalf("raw syntax lost: got %q want %q", got, value)
	}
	if got := s.Groups[0].Rules[1].RawValue; got != `calc(50% - 11px)` {
		t.Fatalf("calc syntax lost: %q", got)
	}
}
func TestComputedFontFamilyList(t *testing.T) {
	for input, want := range map[string]string{
		`"OpenSans-Regular",sans-serif`: "OpenSans-Regular, sans-serif",
		`Open Sans, monospace`:          `"Open Sans", monospace`,
		`Open\ Sans`:                    `"Open Sans"`,
		`"serif", serif`:                `"serif", serif`,
		`\31 face`:                      `"1face"`,
	} {
		if got := ParseValues(input).FontFamilyCSS(); got != want {
			t.Errorf("%s serialized as %s, want %s", input, got, want)
		}
	}
}
