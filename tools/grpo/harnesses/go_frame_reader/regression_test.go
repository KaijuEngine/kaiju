package exercise

import (
	"io"
	"strings"
	"testing"
)

type one struct{ io.Reader }

func (o one) Read(p []byte) (int, error) { return o.Reader.Read(p[:min(1, len(p))]) }
func TestRegression(t *testing.T) {
	for _, s := range []string{"\x00", "\x00\x02", "\x00\x02a"} {
		if v, e := ReadFrame(strings.NewReader(s), 4); v != nil || e != io.ErrUnexpectedEOF {
			t.Error(v, e)
		}
	}
	r := strings.NewReader("\x00\x02xy!")
	if v, e := ReadFrame(one{r}, 2); string(v) != "xy" || e != nil || r.Len() != 1 {
		t.Fatal(v, e)
	}
	if v, e := ReadFrame(strings.NewReader("\x00\x00"), 0); len(v) != 0 || e != nil {
		t.Fatal(e)
	}
}
