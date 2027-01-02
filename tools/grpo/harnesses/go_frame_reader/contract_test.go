package exercise

import (
	"io"
	"strings"
	"testing"
)

func TestContract(t *testing.T) {
	r := strings.NewReader("\x01\x00a")
	if _, e := ReadFrame(r, 255); e != ErrSize || r.Len() != 1 {
		t.Fatal(e)
	}
	if _, e := ReadFrame(strings.NewReader(""), 1); e != io.EOF {
		t.Fatal(e)
	}
}
