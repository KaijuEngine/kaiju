package animation

import (
	"math"
	"slices"
	"testing"
)

func clockClip() Clip {
	c := Clip{Name: "Clock", Duration: 1, Cues: []Cue{
		{Time: 0.75, Reverse: true},
		{Time: 0, Reverse: true},
		{Time: 1, Reverse: true},
		{Time: 0.25},
		{Time: 0.75, Reverse: true},
	}}
	for i := range c.Cues {
		c.Cues[i].Component, c.Cues[i].Event = "machine", "tick"
	}
	return c
}

func TestClockIntervals(t *testing.T) {
	p := mustCompile(t, clockClip())
	var start []int
	p.StartCues(func(i int) { start = append(start, i) })
	if !slices.Equal(start, []int{1}) {
		t.Fatal("start", start)
	}
	for _, tc := range []struct {
		mode           string
		from, to, pose float64
		want           []int
	}{
		{"once", 0, 1.5, 1, []int{3, 0, 4, 2}},
		{"once", 1.5, 1, 1, nil},
		{"once", 2, 0, 0, []int{0, 4, 1}},
		{"once", 0.75, 0.75, 0.75, nil},
		{"loop", 0.75, 1, 0, []int{2, 1}},
		{"loop", 1, 1.25, 0.25, []int{3}},
		{"loop", 0, 2.5, 0.5, []int{3, 0, 4, 2, 1, 3, 0, 4, 2, 1, 3}},
		{"loop", 2.5, 0.5, 0.5, []int{1, 2, 0, 4, 1, 2, 0, 4}},
		{"pingpong", 0.75, 1, 1, []int{2}},
		{"pingpong", 1, 1.75, 0.25, []int{0, 4}},
		{"pingpong", 1.75, 2, 0, []int{1}},
		{"pingpong", 2, 2.25, 0.25, []int{3}},
		{"pingpong", 0, 4.25, 0.25, []int{3, 0, 4, 2, 0, 4, 1, 3, 0, 4, 2, 0, 4, 1, 3}},
		{"pingpong", 3.5, 0, 0, []int{0, 4, 2, 0, 4, 1, 3, 0, 4, 2, 0, 4, 1}},
	} {
		var got []int
		last := tc.from
		err := p.VisitCrossings(tc.from, tc.to, tc.mode, func(i int, elapsed float64) {
			got = append(got, i)
			if tc.to < tc.from && (elapsed > last || elapsed < tc.to) || tc.to > tc.from && (elapsed < last || elapsed > tc.to) {
				t.Errorf("time order %g → %g in %+v", last, elapsed, tc)
			}
			last = elapsed
			at := p.PlaybackTime(elapsed, tc.mode)
			cue := p.clip.Cues[i]
			if at != cue.Time && !(tc.mode == "loop" && at == 0 && cue.Time == 1) {
				t.Errorf("elapsed %v maps to %v, wanted cue at %v in %+v", elapsed, at, cue.Time, tc)
			}
		})
		if err != nil || !slices.Equal(tc.want, got) || p.PlaybackTime(tc.to, tc.mode) != tc.pose {
			t.Errorf("%+v got %v (%v)", tc, got, err)
		}
	}
}

func TestCrossingPartition(t *testing.T) {
	// Starting and ending on decimal frame boundaries in a single update
	// or many must visit exactly the same occurrences in the same order.
	c := clockClip()
	c.Duration = 0.1
	for i := range c.Cues {
		c.Cues[i].Time *= c.Duration
	}
	p := mustCompile(t, c)
	if p.PlaybackTime(0.3, "loop") != 0 {
		t.Fatal("decimal loop failed to wrap")
	}
	for _, mode := range []string{"once", "loop", "pingpong"} {
		for _, reverse := range []bool{false, true} {
			collect := func(count int) []float64 {
				var got []float64
				for i := 0; i < count; i++ {
					a, b := float64(i)/float64(count), float64(i+1)/float64(count)
					if reverse {
						a, b = 1-a, 1-b
					}
					if err := p.VisitCrossings(a, b, mode, func(index int, elapsed float64) {
						got = append(got, float64(index), elapsed)
					}); err != nil {
						t.Fatal(err)
					}
				}
				return got
			}
			if a, b := collect(1), collect(200); !slices.Equal(a, b) {
				t.Errorf("partition changed %s reverse=%v\n%v\n%v", mode, reverse, a, b)
			}
		}
	}
}

func TestDecimalStepAndCueAgree(t *testing.T) {
	p := mustCompile(t, Clip{Name: "Latch", Duration: 1, Tracks: []Track{
		{Component: "door", Property: "locked", Keys: []Key{{Interpolation: "step"}, {Time: 0.2, Value: 1}}},
	}, Cues: []Cue{{Time: 0.2, Component: "door", Event: "click", Reverse: true}}})
	for _, tc := range []struct {
		mode string
		end  float64
	}{
		{"loop", 1.2}, {"loop", 123.2}, {"pingpong", 1.8}, {"pingpong", 2.2},
	} {
		calls := 0
		err := p.Crossings(tc.end-0.1, tc.end, tc.mode, func(int) { calls++ })
		if err != nil || calls != 1 || p.Sample(0, p.PlaybackTime(tc.end, tc.mode)) != 1 {
			t.Fatalf("step and cue out of sync at %+v, calls=%d err=%v", tc, calls, err)
		}
	}
}

func TestCrossingBudget(t *testing.T) {
	p := mustCompile(t, clockClip())
	visited := 0
	for _, tc := range []struct {
		mode     string
		from, to float64
	}{
		{"loop", -1, 0}, {"loop", 0, math.Inf(1)}, {"unknown", 0, 1}, {"once", math.NaN(), 2},
		{"pingpong", 0, 1 << 50}, {"loop", 0, 1 << 30}, {"loop", math.MaxFloat64, 1},
	} {
		if p.Crossings(tc.from, tc.to, tc.mode, func(int) { visited++ }) == nil || visited != 0 {
			t.Fatalf("accepted %+v or dispatched partial batch", tc)
		}
	}
	// A tiny positive duration and huge elapsed time must terminate.
	c := clockClip()
	c.Duration = math.SmallestNonzeroFloat64
	c.Cues = c.Cues[1:2]
	p = mustCompile(t, c)
	if p.Crossings(0, 1, "loop", func(int) { visited++ }) == nil || visited != 0 {
		t.Fatal("unrepresentable cycles")
	}
}

func TestPlaybackAllocations(t *testing.T) {
	p := mustCompile(t, testClip())
	var calls int
	if n := testing.AllocsPerRun(100, func() {
		_ = p.Sample(0, p.PlaybackTime(3.2, "loop"))
		if err := p.Crossings(0, 7, "pingpong", func(int) { calls++ }); err != nil {
			panic(err)
		}
	}); n != 0 || calls == 0 {
		t.Fatalf("%g allocations, %d calls", n, calls)
	}
}
