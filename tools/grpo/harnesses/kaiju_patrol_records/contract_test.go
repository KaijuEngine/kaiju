package gameplay

import (
	"testing"
)

func TestContract(t *testing.T) {
	if (Patrol{}).Total() != 0 {
		t.Fatal("empty")
	}
}
