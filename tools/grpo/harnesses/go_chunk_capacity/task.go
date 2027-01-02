package exercise

import ()

func Chunks[T any](s []T, n int) [][]T {
	if n <= 0 {
		return nil
	}
	var r [][]T
	for len(s) > 0 {
		k := min(n, len(s))
		r = append(r, s[:k])
		s = s[k:]
	}
	return r
}
