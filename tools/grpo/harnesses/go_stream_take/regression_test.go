package exercise

import (
	"context"
	"slices"
	"testing"
	"time"
)

func TestRegression(t *testing.T) {
	c := make(chan string, 2)
	c <- "a"
	c <- "b"
	close(c)
	v, e := Take(context.Background(), c, 1)
	if len(c) != 1 || e != nil || !slices.Equal(v, []string{"a"}) {
		t.Error(v, e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	in := make(chan string)
	sent := make(chan struct{})
	go func() { in <- "x"; cancel(); close(sent) }()
	done := make(chan bool, 1)
	go func() { v, e := Take(ctx, in, 4); done <- slices.Equal(v, []string{"x"}) && e == context.Canceled }()
	select {
	case ok := <-done:
		if !ok {
			t.Error("partial")
		}
	case <-time.After(time.Second):
		t.Error("blocked")
	}
	<-sent
	close(in)
}
