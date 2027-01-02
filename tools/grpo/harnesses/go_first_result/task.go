package exercise

import (
	"context"
)

func Await(ctx context.Context, c <-chan int) (int, error) {
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case v := <-c:
		return v, nil
	}
}
