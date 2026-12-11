package properties

import (
	"testing"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func TestNESBoxShadowPaintImpact(t *testing.T) {
	var panel ui.Panel
	if err := (BoxShadow{}).Process(&panel, &document.Element{}, style.ParseValues("4px 0 red"), nil); err != nil {
		t.Fatalf("real box-shadow processor rejected zero-blur shadow: %v", err)
	}
	if (BoxShadow{}).StyleImpact() != document.StyleImpactPaint {
		t.Fatal("shadow relayouts")
	}
}
