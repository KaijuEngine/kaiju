// Copyright (c) 2015-present Brent Farris. MIT License.

package backend

import (
	"math"
	"testing"
)

func TestWebAudioBlockClock(t *testing.T) {
	for _, rate := range []int{44100, 48000, 96000} {
		d := webAudioData{rate: rate, samples: 2048}
		for i := range 2000 {
			want := float64(128+i*d.samples) / float64(rate)
			start, drained := d.blockStart(max(0, want-.1))
			if drained || math.Abs(start-want)*float64(rate) > .001 {
				t.Fatalf("%dHz block %d started at %g, want %g", rate, i, start, want)
			}
		}
		now := d.next + 6
		start, drained := d.blockStart(now)
		if !drained || start <= now || start > now+.004 {
			t.Fatalf("late block started at %g after clock reached %g", start, now)
		}
		if next, drained := d.blockStart(now); drained || next != start+float64(d.samples)/float64(rate) {
			t.Fatalf("queue failed to resume contiguous blocks at %dHz", rate)
		}
	}
}
