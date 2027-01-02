package exercise

import (
	"context"
)

func Forward(ctx context.Context, in <-chan int) <-chan int {
	out := make(chan int)
	go func() { defer close(out); pump(ctx, in, out) }()
	return out
}
func pump(ctx context.Context, in <-chan int, out chan<- int) {
	for v := range in {
		out <- v
	}
}
