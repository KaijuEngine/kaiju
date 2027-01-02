package exercise

import (
	"context"
)

func Take(ctx context.Context, in <-chan string, n int) ([]string, error) {
	var r []string
	for v := range in {
		if len(r) >= n {
			break
		}
		r = append(r, v)
	}
	return r, nil
}
