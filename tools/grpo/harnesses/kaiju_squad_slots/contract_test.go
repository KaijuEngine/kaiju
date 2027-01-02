package gameplay

import (
	"testing"
)

func TestContract(t *testing.T) {
	if len((Squad{}).Linked()) != 0 {
		t.Fatal("empty")
	}
}
