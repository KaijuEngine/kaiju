package document

import (
	"testing"

	"kaijuengine.com/engine/ui/markup/css/style"
)

func TestNESPaintValuesInvalidate(t *testing.T) {
	a := style.Inline("box-shadow:0 4px red,4px 0 blue")[0]
	b := style.Inline("box-shadow:0 4px red,4px 0 green")[0]
	if sourceRuleListsEqual([]style.Rule{a}, []style.Rule{b}) || ruleComputedEqual(a, b) {
		t.Fatal("different raw shadow lists were treated as identical")
	}
}
