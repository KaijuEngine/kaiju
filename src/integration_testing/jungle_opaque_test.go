//go:build debug && editor

package integration_testing

import (
	"image"
	"image/color"
	"math"
	"testing"
)

func TestJungleOpaqueComparison(t *testing.T) {
	rect := image.Rect(0, 0, 2, 2)
	a, b := image.NewRGBA(rect), image.NewRGBA(rect)
	if d := compareJungleOpaque(30, a, b); d != (jungleOpaqueDiff{Pose: 30, Pixels: 4}) || d.failed() {
		t.Fatalf("identical frame differed: %+v", d)
	}
	a.SetRGBA(0, 0, color.RGBA{R: 8, A: 255})
	b.SetRGBA(1, 1, color.RGBA{G: 9, B: 12, A: 255})
	want := jungleOpaqueDiff{Pose: 60, Pixels: 4, Different: 2, LargeErrors: 1, MaxError: 12, RMSE: math.Sqrt((64 + 81 + 144) / 12.0)}
	if got := compareJungleOpaque(60, a, b); got != want || !got.failed() {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestJungleOpaqueThresholds(t *testing.T) {
	d := jungleOpaqueDiff{Pixels: 1000, LargeErrors: 1, RMSE: 1}
	if d.failed() {
		t.Fatal("rejected frame at tolerance limits")
	}
	d.LargeErrors, d.RMSE = 2, 0.5
	if !d.failed() {
		t.Fatal("missed localized errors")
	}
	d.LargeErrors, d.RMSE = 0, 1.01
	if !d.failed() {
		t.Fatal("missed overall error")
	}
}
