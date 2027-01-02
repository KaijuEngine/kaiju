package exercise

import (
	"testing"
)

func TestContract(t *testing.T) {
	if CloneIndex(map[string][]int(nil)) != nil || CloneIndex(map[int][]byte{}) == nil {
		t.Fatal("nilness")
	}
}
