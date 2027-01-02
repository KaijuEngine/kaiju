package exercise

import (
	"testing"
)

func TestContract(t *testing.T) {
	q := NewQuota(4)
	if q.Reserve(5) || !q.Reserve(4) || q.Left() != 0 {
		t.Fatal(q.Left())
	}
}
