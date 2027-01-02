package exercise

import (
	"testing"
)

func TestContract(t *testing.T) {
	if n, e := ParseField("x", "-012"); n != -12 || e != nil {
		t.Fatal(n, e)
	}
}
