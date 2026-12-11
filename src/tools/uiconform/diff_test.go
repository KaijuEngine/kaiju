package main

import (
	"image"
	"image/color"
	"testing"
)

func TestNESDiffDetectsMissingPixel(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 900, 700))
	b := image.NewRGBA(a.Bounds())
	b.Set(450, 350, color.White)
	n, e := differentPixels(a, b)
	if e != nil || n != 1 {
		t.Fatalf("one missing geometry pixel must fail: n=%d err=%v", n, e)
	}
}
