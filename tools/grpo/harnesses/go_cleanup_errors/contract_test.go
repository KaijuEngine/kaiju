package exercise

import (
	"io"
	"strings"
	"testing"
)

func TestContract(t *testing.T) {
	if CloseAll(nil, io.NopCloser(strings.NewReader(""))) != nil {
		t.Fatal("unexpected error")
	}
}
