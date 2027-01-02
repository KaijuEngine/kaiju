package exercise

import (
	"slices"
	"testing"
)

func TestRegression(t *testing.T) {
	type words []string
	a := words{"", "a", "b", "tail"}
	var r words = Filter(a[:3], func(s string) bool { return s != "" })
	if !slices.Equal(r, words{"a", "b"}) || &r[0] != &a[0] || a[2] != "" || a[3] != "tail" {
		t.Fatal(a)
	}
	if testing.AllocsPerRun(50, func() { Filter(a, func(string) bool { return true }) }) != 0 {
		t.Fatal("allocated")
	}
}
