package css

import (
	"testing"

	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func TestNESCollectedCascade(t *testing.T) {
	s := style.StyleSheet{}
	s.Add(`.nes-btn.is-primary{color:red!important}.nes-btn{color:blue}button::after{content:""}.bad::unknown,button{color:pink}@media screen and (max-width:768px){button{height:20px}}@supports (-moz-appearance:meterbar){button{color:black}}`, style.OriginAuthor, "")
	root := document.NewHTML(`<button class="nes-btn is-primary" style="color:green">A</button>`)
	e := root.FindElementsByTag("button")[0]
	ctx := style.ConditionContext{Width: 768, MediaType: "screen", DPR: 1}
	z := Stylizer{Context: &ctx}
	got := z.CollectElementRules(s, e, "")
	if len(got) != 2 || got[1].Property != "color" || got[1].RawValue != "red" || got[0].Property != "height" {
		t.Fatalf("collected rules=%#v", got)
	}
	if got := z.CollectElementRules(s, e, "after"); len(got) != 1 || got[0].Property != "content" {
		t.Fatalf("pseudo rules=%#v", got)
	}
	ctx.Width = 769
	got = z.CollectElementRules(s, e, "")
	if len(got) != 1 || got[0].RawValue != "red" {
		t.Fatalf("resize rules=%#v", got)
	}
}

func TestNESCascadePriority(t *testing.T) {
	for _, tc := range []struct {
		name          string
		first, second style.Rule
		want          string
	}{
		{"specificity", style.Rule{RawValue: "red", Specificity: style.Specificity{Classes: 2}}, style.Rule{RawValue: "blue", Specificity: style.Specificity{Classes: 1}}, "red"},
		{"author beats default", style.Rule{RawValue: "red", Origin: style.OriginAuthor}, style.Rule{RawValue: "blue", Origin: style.OriginUserAgent}, "red"},
		{"important beats inline", style.Rule{RawValue: "red", Important: true}, style.Rule{RawValue: "blue", Inline: true}, "red"},
		{"source order", style.Rule{RawValue: "red", SourceOrder: 2}, style.Rule{RawValue: "blue", SourceOrder: 1}, "red"},
		{"later tie", style.Rule{RawValue: "red"}, style.Rule{RawValue: "blue"}, "blue"},
		{"user important", style.Rule{RawValue: "red", Origin: style.OriginUser, Important: true}, style.Rule{RawValue: "blue", Origin: style.OriginAuthor, Important: true, Inline: true}, "red"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.first.Property = "color"
			tc.second.Property = "color"
			if got := style.Cascade([]style.Rule{tc.first, tc.second}); len(got) != 1 || got[0].RawValue != tc.want {
				t.Fatalf("cascade=%#v want %s", got, tc.want)
			}
		})
	}
}
