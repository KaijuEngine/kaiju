package gameplay

import (
	"testing"
)

func TestContract(t *testing.T) {
	p := &Preview{Width: 320, Height: 200}
	w, h, _, _ := p.WindowGeometry()
	if w != 320 || h != 200 {
		t.Fatal(w, h)
	}
}
