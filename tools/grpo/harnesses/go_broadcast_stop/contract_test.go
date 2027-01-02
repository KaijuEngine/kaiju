package exercise

import (
	"testing"
)

func TestContract(t *testing.T) {
	s := NewSignal()
	if s.Done() == nil || s.Done() != s.Done() {
		t.Fatal("channel identity")
	}
	select {
	case <-s.Done():
		t.Fatal("premature")
	default:
	}
}
