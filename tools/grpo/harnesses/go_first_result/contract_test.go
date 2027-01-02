package exercise

import (
	"context"
	"testing"
)

func TestContract(t *testing.T) {
	c := make(chan int, 1)
	c <- 0
	close(c)
	if v, err := Await(context.Background(), c); v != 0 || err != nil {
		t.Fatal(v, err)
	}
}
