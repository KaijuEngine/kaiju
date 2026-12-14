package jungle

import (
	"encoding/json"
	"fmt"
	"math"
	"runtime"
	"slices"
	"time"
)

// CheckLegacySettings keeps archived single-pass controls comparable to
// new reports. The current renderer no longer emits these fields.
func CheckLegacySettings(fields map[string]json.RawMessage) error {
	for key, off := range map[string]string{
		"MaskedPrepass": `"off"`, "MaskedShading": "false", "VegetationOrdering": "false",
	} {
		if v, ok := fields[key]; ok && string(v) != off {
			return fmt.Errorf("unsupported historical benchmark setting %s=%s", key, v)
		}
	}
	return nil
}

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
