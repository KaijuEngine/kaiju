package exercise

import (
	"testing"
)

func TestContract(t *testing.T) {
	var r Result
	for i := 1; i < 4; i++ {
		v, e := r.Resolve(func() (int, error) { return i, nil })
		if e != nil || v != 1 {
			t.Fatal(v)
		}
	}
}
