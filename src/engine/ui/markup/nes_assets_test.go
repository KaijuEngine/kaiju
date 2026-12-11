package markup

import (
	"testing"

	"kaijuengine.com/engine/ui/markup/css"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

type nesAssetWindow struct{}

func (nesAssetWindow) Width() int                 { return 900 }
func (nesAssetWindow) Height() int                { return 700 }
func (nesAssetWindow) DotsPerMillimeter() float64 { return 96 / 25.4 }

func TestNESAuthorBeatsUADefault(t *testing.T) {
	s := documentDefaultStyle(false)
	s.Add(`button{background-color:red}`, style.OriginAuthor, "")
	e := document.NewHTML(`<button class="button">Default</button>`).FindElementsByTag("button")[0]
	got := ""
	for _, r := range (css.Stylizer{}).CollectElementRules(s, e, "") {
		if r.Property == "background-color" && r.Invocation == style.RuleInvokeImmediate {
			got = r.Values[0].Str
		}
	}
	if got != "red" {
		t.Fatalf("author color=%q, UA specificity must not beat author", got)
	}
}
func TestNESStandardUADoesNotImposeParagraphWidth(t *testing.T) {
	s := documentDefaultStyle(true)
	e := document.NewHTML(`<p class="title">Test</p>`).FindElementsByTag("p")[0]
	for _, r := range (css.Stylizer{}).CollectElementRules(s, e, "") {
		if r.Property == "width" {
			t.Fatalf("standard HTML inherited Kaiju width policy: %+v", r)
		}
	}
}
