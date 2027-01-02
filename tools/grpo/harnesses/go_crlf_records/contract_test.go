package exercise

import (
	"slices"
	"strings"
	"testing"
)

func TestContract(t *testing.T) {
	v, e := Records(strings.NewReader(" a \r\nb\n"))
	if e != nil || !slices.Equal(v, []string{" a ", "b"}) {
		t.Fatal(v, e)
	}
}
