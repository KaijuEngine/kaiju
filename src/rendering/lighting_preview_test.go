package rendering

import (
	"testing"

	"kaijuengine.com/rendering/lighting"
)

func TestLightingPreviewLegacyShadowState(t *testing.T) {
	m := NewRenderViewManager()
	v, _ := m.Default()
	v.SetIncrementalShadows(true)
	v.SetShadowScrollEnabled(false)
	v.SetStaticShadowCache(false)
	v.SetShadowRing(false)
	v.SetShadowReceiverCulling(false)
	before := v.Options()
	var p LightingPreview
	if err := p.Apply(v, lighting.Default().Default); err != nil {
		t.Fatal(err)
	}
	v.SetTemporalAA(true)
	p.Reset(v)
	got := v.Options()
	if p.Active(v) || !got.TemporalAA || got.Lighting != before.Lighting || got.incrementalShadows != before.incrementalShadows ||
		got.disableShadowScroll != before.disableShadowScroll || got.shadowRing != before.shadowRing || got.shadowReceivers != before.shadowReceivers || v.geometry.staticShadows {
		t.Fatal("legacy camera override or unrelated view options were lost")
	}
	if err := p.Apply(v, lighting.Default().Default); err != nil {
		t.Fatal(err)
	}
	v.SetSkyBake(new(lighting.Bake))
	if p.Active(v) {
		t.Fatal("stale stage lighting")
	}
	p.Reset(v)
	if v.Lighting() != lighting.Default().Default {
		t.Fatal("reset overwrote replacement lighting")
	}
}

func TestCapturePresentedTiming(t *testing.T) {
	g := new(GPUDevice)
	g.LogicalDevice.SwapChain.Images = make([]TextureId, 3)
	var dst GPUFrameTiming
	if g.CapturePresentedTiming(&dst) == nil || g.timing.Load() != nil {
		t.Fatal("unexpected disabled timing")
	}
	defer g.ObserveGPUTiming()()
	timer := g.timing.Load()
	for i := range 3 {
		g.Painter.currentFrame = (i + 1) % 3
		if g.CapturePresentedTiming(&dst) == nil {
			t.Fatal("unsubmitted slot captured")
		}
		slot := &timer.slots[i]
		slot.submitted, slot.count = true, 1
		if err := g.CapturePresentedTiming(&dst); err != nil || slot.output != &dst || dst.Sequence != 0 {
			t.Fatal("wrong presented slot", i, err)
		}
		if g.CapturePresentedTiming(new(GPUFrameTiming)) == nil || slot.output != &dst {
			t.Fatal("stole an existing profile")
		}
		timer.validBits = 64
		timer.period = 1
		timer.values[1] = uint64(i + 1)
		timer.publish(slot)
		if dst.Sequence != uint64(i+1) || dst.Duration.Nanoseconds() != int64(i+1) || slot.output != nil {
			t.Fatal("wrong completed frame", dst.Sequence)
		}
	}
}
