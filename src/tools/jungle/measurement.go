package jungle

import (
	"math"
	"runtime"
	"slices"
	"time"
)

// Measurement records wall time in milliseconds and process-wide Go heap
// deltas. Allocate all sample storage before taking the first snapshot.
type Measurement struct {
	Frames                                int
	MedianMS, P95MS, P99MS, P999MS, MaxMS float64
	TotalMallocs, TotalBytes              uint64
	GCs                                   uint32
}

func Summarize(samples []time.Duration, before, after runtime.MemStats) Measurement {
	slices.Sort(samples)
	ms := func(p float64) float64 {
		return float64(samples[int(math.Ceil(p*float64(len(samples))))-1]) / 1e6
	}
	return Measurement{len(samples), ms(.5), ms(.95), ms(.99), ms(.999), ms(1), after.Mallocs - before.Mallocs, after.TotalAlloc - before.TotalAlloc, after.NumGC - before.NumGC}
}
