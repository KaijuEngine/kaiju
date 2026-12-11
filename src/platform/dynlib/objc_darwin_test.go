//go:build !ios

package dynlib

import (
	"runtime"
	"testing"
)

func TestFoundationMessages(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer Pool()()

	// NSValue exercises both Intel's stack arguments and indirect return,
	// and Apple Silicon's four floating-point argument and return registers.
	rect := [4]float64{-13.25, 8.5, 512.75, 42.125}
	value := FloatMessage(Class("NSValue"), "valueWithRect:", rect).Result
	if got := Rect(value, "rectValue"); got != rect {
		t.Errorf("NSRect round trip got %v, want %v", got, rect)
	}
	number := FloatMessage(Class("NSNumber"), "numberWithDouble:", rect).Result
	if got := FloatMessage(number, "doubleValue", [4]float64{}).Returned[0]; got != rect[0] {
		t.Errorf("double round trip got %v, want %v", got, rect[0])
	}
	const title = "Kaiju 🎮"
	if got := GoString(NSString(title)); got != title {
		t.Errorf("NSString round trip got %q, want %q", got, title)
	}
}
