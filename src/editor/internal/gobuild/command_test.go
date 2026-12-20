package gobuild

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestWithPrecision(t *testing.T) {
	tags := []string{"debug", "unchanged"}
	got := WithPrecision(tags[:1])
	if got[0] != "debug" || tags[1] != "unchanged" || slices.Contains(got, "F64") != (matrix.FloatBits == 64) {
		t.Fatalf("wrong build tags %v, original %v", got, tags)
	}
	if !slices.Equal(WithPrecision([]string{"F64"}), []string{"F64"}) {
		t.Fatal("explicit F64 tag changed")
	}
}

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
