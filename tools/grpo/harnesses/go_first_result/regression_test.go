package exercise

import (
	"context"
	"errors"
	"io"
	"testing"
)

func TestRegression(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	e := errors.New("stop")
	cancel(e)
	c := make(chan int, 1)
	c <- 7
	if _, err := Await(ctx, c); err != e || len(c) != 1 {
		t.Error(err)
	}
	close(c)
	for range c {
	}
	if _, err := Await(context.Background(), c); err != io.EOF {
		t.Fatal(err)
	}
	ctx, cancel = context.WithCancelCause(context.Background())
	go cancel(e)
	if _, err := Await(ctx, nil); err != e {
		t.Fatal(err)
	}
}
