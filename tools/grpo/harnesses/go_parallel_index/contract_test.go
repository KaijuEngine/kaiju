package exercise

import (
	"slices"
	"testing"
)

func TestContract(t *testing.T) {
	v := Map([]string{"ab", "c"}, 1, func(s string) int { return len(s) })
	if !slices.Equal(v, []int{2, 1}) {
		t.Fatal(v)
	}
}
