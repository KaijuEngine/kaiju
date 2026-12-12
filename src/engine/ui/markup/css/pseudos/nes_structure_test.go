package pseudos

import (
	"testing"

	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func TestNESLastChildTestsCandidate(t *testing.T) {
	root := document.NewHTML(`<div><span>A</span><!-- comment --><span>B</span>after</div>`)
	spans := root.FindElementsByTag("span")
	for i, e := range spans {
		got, err := (LastChild{}).Process(e, style.SelectorPart{Name: "last-child"})
		if err != nil {
			t.Fatal(err)
		}
		if match := len(got) == 1 && got[0] == e; match != (i == 1) {
			t.Fatalf("candidate %d matched=%v", i, match)
		}
	}
	if _, err := (LastChild{}).Process(root, style.SelectorPart{}); err != nil {
		t.Fatal(err)
	}
}

func TestNESFirstChildTestsCandidate(t *testing.T) {
	root := document.NewHTML(`<div>before<!-- comment --><span id="first">A</span> <span id="second">B</span>after</div>`)
	spans := root.FindElementsByTag("span")
	if len(spans) != 2 {
		t.Fatal("invalid fixture")
	}
	for i, e := range spans {
		got, err := (FirstChild{}).Process(e, style.SelectorPart{Name: "first-child"})
		if err != nil {
			t.Fatal(err)
		}
		if match := len(got) == 1 && got[0] == e; match != (i == 0) {
			t.Fatalf("candidate %q matched=%v; returned %#v", e.Attribute("id"), match, got)
		}
	}
}
