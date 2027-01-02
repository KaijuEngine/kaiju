package exercise

import (
	"testing"
)

func TestContract(t *testing.T) {
	k, v, e := SplitPair("a=")
	if k != "a" || v != "" || e != nil {
		t.Fatal(k, v, e)
	}
	if _, _, e := SplitPair("=x"); e != ErrPair {
		t.Fatal(e)
	}
}
