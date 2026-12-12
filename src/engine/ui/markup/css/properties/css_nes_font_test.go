package properties

import (
	"testing"

	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/rendering"
)

func TestNESFontPropagationSkipsUnrenderedDOM(t *testing.T) {
	root := document.NewHTML(`<select><option selected>Choose</option><option>Next</option></select>`)
	tests := []struct {
		name  string
		apply func(*document.Element)
	}{
		{"weight", func(e *document.Element) { setChildrenFontWeight(e, "400") }},
		{"style", func(e *document.Element) { setChildrenFontStyle(e, "normal") }},
		{"family", func(e *document.Element) { setChildrenFontFace(e, rendering.FontFace("Press Start 2P")) }},
		{"size", func(e *document.Element) { applyComputedFontSize(e, 16, 16) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.apply(root)
			tt.apply(nil)
		})
	}
}

func TestNESFontFamilyEmptyValuesReturnError(t *testing.T) {
	for _, values := range []style.Values{nil, {{Str: ""}}, {{Str: `""`}}} {
		if err := (FontFamily{}).Process(nil, &document.Element{}, values, nil); err == nil {
			t.Fatalf("font-family %#v must return an error", values)
		}
	}
}
