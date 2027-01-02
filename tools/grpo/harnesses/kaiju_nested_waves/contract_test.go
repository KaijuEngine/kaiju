package gameplay

import (
	"testing"
)

func TestContract(t *testing.T) {
	if (Encounter{}).Count("a") != 0 {
		t.Error("empty")
	}
}
