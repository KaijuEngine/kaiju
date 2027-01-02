package exercise

import (
	"testing"
)

func TestContract(t *testing.T) {
	if Filter([]int(nil), func(int) bool { return false }) != nil {
		t.Fatal("nil")
	}
}
