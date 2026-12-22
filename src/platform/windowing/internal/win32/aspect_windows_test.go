package win32

import "testing"

func TestConstrainClient(t *testing.T) {
	for edge := uintptr(1); edge <= 8; edge++ {
		r := rect{10, 20, 1306, 960}
		constrainClient(&r, edge, 16, 40, 16, 9)
		if (r.right-r.left-16)*9 != (r.bottom-r.top-40)*16 {
			t.Fatal(edge, r)
		}
		if edge == 4 || edge == 5 {
			if r.bottom != 960 {
				t.Fatal(edge, r)
			}
		} else if r.top != 20 {
			t.Fatal(edge, r)
		}
	}
}
