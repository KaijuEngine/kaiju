package exercise

import (
	"errors"
	"testing"
)

type closeFn func() error

func (f closeFn) Close() error { return f() }
func TestRegression(t *testing.T) {
	a, b := errors.New("a"), errors.New("b")
	order := ""
	e := CloseAll(closeFn(func() error { order += "1"; return a }), nil, closeFn(func() error { order += "2"; return b }))
	if order != "21" || !errors.Is(e, a) || !errors.Is(e, b) {
		t.Fatal(order, e)
	}
}
