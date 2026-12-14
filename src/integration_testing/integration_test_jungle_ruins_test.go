//go:build debug && editor

package integration_testing

import (
	"testing"
	"time"

	"kaijuengine.com/rendering"
)

func TestJungleGPUReportUsesCompletedSamplesOnce(t *testing.T) {
	var slots [6]rendering.GPUFrameTiming
	for i, sequence := range []uint64{0, 1, 1, 2, 2, 4} {
		s := &slots[i]
		s.Supported = true
		s.Sequence = sequence
		s.Duration = time.Duration(sequence) * time.Millisecond
		s.Dropped = 1
		s.Count = 1
		s.Passes[0] = rendering.GPUPassTiming{Name: "opaque", Duration: s.Duration / 2}
	}
	r := summarizeGPU(slots[:])
	if !r.Supported || r.Samples != 3 || r.DroppedPasses != 3 || r.MedianMS != 2 || r.P95MS != 4 || r.PassMedianMS["opaque"] != 1 {
		t.Fatalf("incorrect completed timings %+v", r)
	}
	if r := summarizeGPU(slots[:1]); !r.Supported || r.Samples != 0 || len(r.PassMedianMS) != 0 {
		t.Fatalf("unavailable sample contributed timings %+v", r)
	}
}
