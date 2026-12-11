package properties

import (
	"testing"

	"kaijuengine.com/engine/ui/markup/css/style"
)

func TestNESButtonInheritsComputedFontSize(t *testing.T) {

	if got := style.ParseValues("inherit")[0].FontSize(style.LengthContext{ParentFontSize: 20}); got != 20 {
		t.Fatalf("button caption font-size:inherit resolves to %g, want parent computed 20 (zero collapses native buttons)", got)
	}
}
