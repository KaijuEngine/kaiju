package gobuild

import (
	"slices"
	"testing"
)

func TestDesktopEnvironment(t *testing.T) {
	for _, value := range []string{"", "0", "1"} {
		t.Setenv("CGO_ENABLED", value)
		want := "0"
		if value == "1" {
			want = "1"
		}
		if !slices.Contains(Command("build").Environ(), "CGO_ENABLED="+want) {
			t.Errorf("expected CGO_ENABLED=%s", want)
		}
	}
}
