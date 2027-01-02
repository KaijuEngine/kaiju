package exercise

import (
	"testing"
)

func TestContract(t *testing.T) {
	if Prefix("ok", 9) != "ok" || Prefix("hi", -1) != "" {
		t.Fatal("bounds")
	}
}
