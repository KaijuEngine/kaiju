package engine

import (
	"fmt"
	"testing"
)

// Reuse a small set of owners to measure the scheduler independently of the
// memory needed for 100k transforms. The timed loop excludes admission.
func benchmarkComponents(n, every int) *Host {
	h := lifecycleHost()
	enabled, disabled := h.NewEntity(), h.NewEntity()
	disabled.Deactivate()
	for i := range n {
		e := disabled
		if every > 0 && i%every == 0 {
			e = enabled
		}
		AddComponent[batchProbe](e)
	}
	h.beginComponents()
	h.endComponents()
	return h
}

func BenchmarkComponentDispatch(b *testing.B) {
	for _, n := range []int{1, 100, 1000, 10000, 100000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.Run("Handwritten", func(b *testing.B) {
				values := make([]batchProbe, n)
				h := lifecycleHost()
				ctx := Context{h, h.NewEntity()}
				b.ReportAllocs()
				for b.Loop() {
					for i := range values {
						values[i].Update(ctx, .125)
					}
				}
			})
			for _, tc := range []struct {
				label string
				every int
			}{{"Generated", 1}, {"OnePercent", 100}, {"Disabled", 0}} {
				b.Run(tc.label, func(b *testing.B) {
					h := benchmarkComponents(n, tc.every)
					b.ReportAllocs()
					for b.Loop() {
						h.updateComponents(.125)
					}
				})
			}
			b.Run("ManualInline", func(b *testing.B) {
				values := make([]batchProbe, n)
				u := NewUpdater()
				for i := range values {
					u.AddUpdate(func(float64) { values[i].Update(Context{}, .125) })
				}
				u.Update(.125)
				b.ReportAllocs()
				for b.Loop() {
					u.Update(.125)
				}
			})
		})
	}
}

func BenchmarkComponentReuse(b *testing.B) {
	h := lifecycleHost()
	e := h.NewEntity()
	cycle := func() {
		AddComponent[batchProbe](e)
		h.beginComponents()
		RemoveComponent[batchProbe](e)
		h.endComponents()
	}
	cycle()
	cycle()
	b.ReportAllocs()
	for b.Loop() {
		cycle()
	}
}
