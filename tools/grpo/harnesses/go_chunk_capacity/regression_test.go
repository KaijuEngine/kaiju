package exercise

import (
	"slices"
	"testing"
)

func TestRegression(t *testing.T) {
	a := []int{1, 2, 3, 4}
	b := Chunks(a[:3], 2)
	b[0][0] = 9
	for _, p := range b {
		_ = append(p, 7)
	}
	if !slices.Equal(a, []int{9, 2, 3, 4}) {
		t.Fatal(a)
	}
}
