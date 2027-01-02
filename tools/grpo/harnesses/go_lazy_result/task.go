package exercise

import (
	"sync"
)

type Result struct {
	once sync.Once
	v    int
	err  error
}

func (r *Result) Resolve(load func() (int, error)) (int, error) {
	if r.v == 0 {
		r.v, r.err = load()
	}
	return r.v, r.err
}
