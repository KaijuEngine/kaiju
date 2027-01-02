package exercise

import (
	"testing"
)

func TestRegression(t *testing.T) {
	m := map[int][]string{1: {"a"}, 2: nil, 3: {}}
	r := CloneIndex(m)
	r[1][0] = "b"
	delete(r, 2)
	if m[1][0] != "a" || len(m) != 3 || r[3] == nil || CloneIndex(m)[2] != nil {
		t.Fatal(m, r)
	}
}
