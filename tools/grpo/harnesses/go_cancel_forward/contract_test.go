package exercise

import (
	"context"
	"slices"
	"testing"
)

func TestContract(t *testing.T) {
	in := make(chan int, 2)
	in <- 2
	in <- 5
	close(in)
	var got []int
	for v := range Forward(context.Background(), in) {
		got = append(got, v)
	}
	if !slices.Equal(got, []int{2, 5}) {
		t.Fatal(got)
	}
}
