package properties

import (
	"testing"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func TestNESBorderImageShorthandReset(t *testing.T) {
	var panel ui.Panel
	if err := (BorderImage{}).Process(&panel, &document.Element{}, style.Values{{Str: "none"}}, nil); err != nil {
		t.Fatalf("border-image reset rejected: %v", err)
	}
}
