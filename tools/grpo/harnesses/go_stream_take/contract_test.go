package exercise

import (
	"context"
	"slices"
	"testing"
)

func TestContract(t *testing.T) {
	c := make(chan string, 1)
	c <- "a"
	close(c)
	v, e := Take(context.Background(), c, 5)
	if e != nil || !slices.Equal(v, []string{"a"}) {
		t.Fatal(v, e)
	}
}
