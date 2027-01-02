package exercise

import (
	"testing"
)

func TestRegression(t *testing.T) {
	for i, w := range []string{"", "a", "a", "aé", "aé", "aé", "aé", "aé🐈"} {
		if v := Prefix("aé🐈!", i); v != w {
			t.Error(i, v)
		}
	}
	if testing.AllocsPerRun(50, func() { _ = Prefix("日本", 4) }) > 0 {
		t.Error("allocated")
	}
}
