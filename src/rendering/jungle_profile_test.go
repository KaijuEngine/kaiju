//go:build jungleprofile

package rendering

import (
	"slices"
	"testing"
	"unsafe"
)

func TestJungleProfileFencedIDs(t *testing.T) {
	// Two chunks in opposite GPU order. Ignore unused capacity and the
	// host fallback bit, and map each chunk to its prototype's model IDs.
	block := &geometryBlock{mapped: make([]byte, 64)}
	words := unsafe.Slice((*uint32)(unsafe.Pointer(&block.mapped[0])), 16)
	copy(words[4:], []uint32{2, 0x80000050, 48, 9999})
	copy(words[8:], []uint32{1, 64, 9999, 9999})
	var frames [2][]JungleGeometry
	timer := gpuTimer{statistics: new(gpuStatisticsPool)}
	timer.jungle.frames = frames[:]
	timer.statistics.values[2] = [4]uint64{30, 60, 25, 100}
	timer.slots[1].statistics.sample.Queries = 3
	timer.jungle.slots[1] = []jungleDraw{{
		dst: &frames[0], query: 2, chunks: []jungleChunk{
			{memory: staticSlice{block, 16, 16}, first: 0, base: 48, size: 3},
			{memory: staticSlice{block, 32, 16}, first: 3, base: 48, size: 2},
		},
	}}
	timer.jungle.endCapture()
	if timer.jungle.frames != nil {
		t.Fatal("timer retained the capture after the last submission")
	}
	timer.readJungleIDs(0)
	if len(frames[0]) != 0 || len(block.free) != 0 {
		t.Fatal("in-flight readback accessed on another slot's fence")
	}
	timer.readJungleIDs(1)
	timer.readJungleIDs(1)
	if len(frames[0]) != 1 || len(frames[1]) != 0 || !slices.Equal(frames[0][0].IDs, []uint32{0, 2, 4}) || frames[0][0].Counts != timer.statistics.counts(2) {
		t.Fatalf("wrong fenced draw %+v", frames)
	}
	if !slices.Equal(block.free, []geometrySpan{{16, 32}}) {
		t.Fatalf("readbacks not freed exactly once: %v", block.free)
	}
}

func TestJungleProfileRejectsInvalidID(t *testing.T) {
	for _, id := range []uint32{32, 0x80000031, 96} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("accepted invalid compact offset %#x", id)
				}
			}()
			c := jungleChunk{base: 48, size: 3}
			c.appendIDs(nil, []uint32{1, id})
		}()
	}
}
