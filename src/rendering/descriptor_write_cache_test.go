/******************************************************************************/
/* descriptor_write_cache_test.go                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
)

func TestDescriptorSignatureMaterialIDs(t *testing.T) {
	signature := func(id string) DescriptorWriteSignature {
		s := NewDescriptorWriteSignature()
		s.AddString(id)
		return s
	}
	// These codepoints share a UTF-8 leading byte.
	a, b := signature("feuille-é"), signature("feuille-è")
	if a.Equal(b) || !a.Equal(signature("feuille-é")) {
		t.Fatal("material identity must include every byte")
	}
	if n := testing.AllocsPerRun(100, func() {
		if !a.Equal(signature("feuille-é")) {
			t.Fatal("unstable signature")
		}
	}); n != 0 {
		t.Fatalf("signature allocated %g times", n)
	}
}

func TestDescriptorWriteCacheSkipsUnchangedSignature(t *testing.T) {
	var cache DescriptorWriteCache
	signature := NewDescriptorWriteSignature()
	signature.AddUint64(10)
	signature.AddString("material")

	if !cache.ShouldWrite(0, signature) {
		t.Fatalf("first descriptor signature should write")
	}
	if cache.ShouldWrite(0, signature) {
		t.Fatalf("unchanged descriptor signature should not write")
	}

	changed := signature
	changed.AddUint64(20)
	if !cache.ShouldWrite(0, changed) {
		t.Fatalf("changed descriptor signature should write")
	}
}

func TestDescriptorWriteCacheInvalidates(t *testing.T) {
	var cache DescriptorWriteCache
	signature := NewDescriptorWriteSignature()
	signature.AddUint64(10)
	cache.ShouldWrite(1, signature)

	cache.Invalidate()
	if !cache.ShouldWrite(1, signature) {
		t.Fatalf("invalidated descriptor signature should write again")
	}
}

func TestDescriptorSignatureChangesAcrossDescriptorGenerationOnReusedHandle(t *testing.T) {
	var cache DescriptorWriteCache
	var state DrawInstanceViewState
	set := gpu_types.DescriptorSet{GpuHandle: gpu_types.GpuHandle{Handle: unsafe.Pointer(uintptr(0x1000))}}
	globalBuffer := gpu_types.Buffer{GpuHandle: gpu_types.GpuHandle{Handle: unsafe.Pointer(uintptr(0x2000))}}
	var device GPUDevice

	sig0 := descriptorSignatureForDrawGroup(nil, nil, &state, 1, device.descriptorGeneration, set, globalBuffer, nil, NewDescriptorWriteSignature())
	if !cache.ShouldWrite(1, sig0) {
		t.Fatalf("initial descriptor signature should write")
	}
	if cache.ShouldWrite(1, sig0) {
		t.Fatalf("identical descriptor signature in same generation should hit cache")
	}

	// Simulate swapchain rebuild destroying and reallocating the exact same VkBuffer handle (ABA).
	device.invalidateDescriptorCache()
	sig1 := descriptorSignatureForDrawGroup(nil, nil, &state, 1, device.descriptorGeneration, set, globalBuffer, nil, NewDescriptorWriteSignature())
	if sig0.Equal(sig1) {
		t.Fatalf("expected descriptor signature to change when descriptorGeneration advances even with identical handles")
	}
	if !cache.ShouldWrite(1, sig1) {
		t.Fatalf("descriptor cache must rewrite descriptors after swapchain rebuild even when handles match (ABA)")
	}
}
