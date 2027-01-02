package exercise

import ()

func Filter[S ~[]E, E any](s S, keep func(E) bool) S {
	r := s[:0]
	for _, v := range s {
		if keep(v) {
			r = append(r, v)
		}
	}
	return r
}
