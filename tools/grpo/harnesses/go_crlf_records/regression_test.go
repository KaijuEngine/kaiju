package exercise

import (
	"io"
	"slices"
	"strings"
	"testing"
)

type broken struct{}

func (broken) Read([]byte) (int, error) { return 0, io.ErrClosedPipe }
func TestRegression(t *testing.T) {
	s := strings.Repeat("z", 90000)
	v, e := Records(strings.NewReader(s + "\r\n\nx\r"))
	if e != nil || !slices.Equal(v, []string{s, "", "x\r"}) {
		t.Error(len(v), e)
	}
	v, e = Records(io.MultiReader(strings.NewReader("ok\npartial"), broken{}))
	if e != io.ErrClosedPipe || !slices.Equal(v, []string{"ok"}) {
		t.Fatal(v, e)
	}
}
