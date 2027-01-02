package exercise

import (
	"testing"
)

func TestContract(t *testing.T) {
	if Chunks([]int{1}, 0) != nil || len(Chunks([]string{"a", "b", "c"}, 2)) != 2 {
		t.Fatal("groups")
	}
}
