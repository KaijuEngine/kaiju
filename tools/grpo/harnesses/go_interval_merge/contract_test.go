package exercise

import (
	"slices"
	"testing"
)

func TestContract(t *testing.T) {
	if len(Merge(nil)) != 0 || !slices.Equal(Merge([]Span{{1, 2}, {2, 4}}), []Span{{1, 4}}) {
		t.Fatal("touching")
	}
}
