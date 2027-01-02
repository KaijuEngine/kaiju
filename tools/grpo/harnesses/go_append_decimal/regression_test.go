package exercise

import (
	"strconv"
	"testing"
)

func TestRegression(t *testing.T) {
	d := make([]byte, 1, 32)
	d[0] = 35
	for _, n := range []int64{0, -1, -1 << 63, 1<<63 - 1} {
		if string(AppendID(d, n)) != "#"+strconv.FormatInt(n, 10) {
			t.Fatal(n)
		}
	}
	if a := testing.AllocsPerRun(100, func() { d = AppendID(d[:1], -123456789) }); a != 0 {
		t.Fatal(a)
	}
}
