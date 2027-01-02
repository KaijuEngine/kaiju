package exercise

import (
	"testing"
)

func TestRegression(t *testing.T) {
	k, v, e := SplitPair(`x\=y= z\\a=b`)
	if k != "x=y" || v != ` z\a=b` || e != nil {
		t.Error(k, v, e)
	}
	for _, s := range []string{`a=\`, `a\=b`, `z=\q`} {
		k, v, e := SplitPair(s)
		if k != "" || v != "" || e != ErrPair {
			t.Error(s)
		}
	}
}
