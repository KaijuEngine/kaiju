package exercise

import ()

type Span struct{ Lo, Hi int }

func Merge(a []Span) []Span {
	var r []Span
	for _, s := range a {
		if len(r) > 0 && r[len(r)-1].Hi >= s.Lo {
			r[len(r)-1].Hi = s.Hi
		} else {
			r = append(r, s)
		}
	}
	return r
}
