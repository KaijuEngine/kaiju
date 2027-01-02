package exercise

import (
	"testing"
)

func TestContract(t *testing.T) {
	if string(AppendID([]byte("id"), 17)) != "id17" {
		t.Fatal("prefix")
	}
}
