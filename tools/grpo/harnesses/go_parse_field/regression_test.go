package exercise

import (
	"errors"
	"strconv"
	"strings"
	"testing"
)

func TestRegression(t *testing.T) {
	for s, cause := range map[string]error{"1a": strconv.ErrSyntax, "9999999999999999999999": strconv.ErrRange} {
		v, e := ParseField("height", s)
		var f *FieldError
		var n *strconv.NumError
		if v != 0 || !errors.Is(e, cause) || !errors.As(e, &f) || !errors.As(e, &n) || n.Num != s || f.Name != "height" || !strings.Contains(e.Error(), "height") {
			t.Fatal(v, e)
		}
	}
}
