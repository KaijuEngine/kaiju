package rendering

import "testing"

func TestSpriteDrawingOrder(t *testing.T) {
	back := &DrawOrder{Layer: -1, Order: 100}
	front := &DrawOrder{Order: 1}
	a, b := &DrawOrder{Entity: "a"}, &DrawOrder{Entity: "b"}
	g := RenderPassGroup{orderDirty: true, draws: []ShaderDraw{{order: b}, {order: front}, {}, {order: a}, {order: back}}}
	g.orderDraws()
	for i, order := range []*DrawOrder{nil, back, a, b, front} {
		if g.draws[i].order != order {
			t.Fatalf("incorrect order at %d", i)
		}
	}
	back.FrontFirst, front.FrontFirst = true, true
	if CompareDrawOrder(back, front) <= 0 {
		t.Fatal("picking should test topmost sprite first")
	}
}
