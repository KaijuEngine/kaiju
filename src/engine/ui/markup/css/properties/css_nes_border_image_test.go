package properties

import (
	"testing"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func TestNESBorderImageProcessors(t *testing.T) {
	var panel ui.Panel
	for _, p := range []document.CSSProperty{BorderImageWidth{}, BorderImageSlice{}, BorderImageOutset{}, BorderImageRepeat{}} {
		value := "2"
		if p.Key() == "border-image-repeat" {
			value = "stretch"
		}
		if err := p.Process(&panel, &document.Element{}, style.ParseValues(value), nil); err != nil {
			t.Fatalf("%s: %v", p.Key(), err)
		}
	}
}
