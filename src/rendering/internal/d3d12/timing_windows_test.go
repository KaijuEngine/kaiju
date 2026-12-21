//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import "testing"

func TestTimestampRetirement(t *testing.T) {
	d, _ := warpWindow(t, 91, 66)
	timer, err := d.NewTimer(2)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { d.WaitIdle(); timer.Close() }()
	var last uint64
	for i := range 8 {
		if err := d.Begin(91, 66, [4]float32{}); err != nil {
			t.Fatal(err)
		}
		if i >= len(d.slots) {
			var ticks [4]uint64
			timer.Read(d, ticks[:])
			if ticks[0] == 0 || ticks[0] < last || ticks[1] < ticks[0] || ticks[2] < ticks[1] || ticks[3] < ticks[2] {
				t.Fatalf("frame %d, prior %d, read %v", i, last, ticks)
			}
			last = ticks[3]
		}
		for j := range 4 {
			timer.Stamp(d, j)
		}
		timer.Resolve(d, 4)
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
	}
}
