package exercise

import (
	"math"
	"slices"
	"testing"
)

func TestRegression(t *testing.T) {
	a := []Span{{7, 9}, {0, 5}, {2, 3}, {5, 7}, {11, 11}, {math.MinInt, -2}}
	b := slices.Clone(a)
	r := Merge(a)
	if !slices.Equal(r, []Span{{math.MinInt, -2}, {0, 9}}) {
		t.Fatal(r)
	}
	r[0].Lo = 2
	if !slices.Equal(a, b) {
		t.Fatal("mutated")
	}
}
