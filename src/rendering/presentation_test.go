// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"runtime"
	"slices"
	"testing"

	"kaijuengine.com/engine/display"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

func TestSurfaceFormatRetry(t *testing.T) {
	want := vk.SurfaceFormat{Format: vulkan_const.FormatB8g8r8a8Unorm, ColorSpace: vulkan_const.ColorSpaceSrgbNonlinear}
	var attempts uint32
	query := func(_ vk.PhysicalDevice, _ vk.Surface, count *uint32, out *vk.SurfaceFormat) vulkan_const.Result {
		if out == nil {
			attempts++
			*count = attempts
			return vulkan_const.Success
		}
		if *count != attempts {
			t.Fatalf("buffer size %d, want %d", *count, attempts)
		}
		if attempts == 1 {
			*out = vk.SurfaceFormat{Format: want.Format, ColorSpace: vulkan_const.ColorSpacePassThrough}
			return vulkan_const.Incomplete
		}
		// The list shrank again after the second count query.
		*count = 1
		*out = want
		return vulkan_const.Success
	}
	got, err := querySurfaceList(nil, 0, "surface format", query)
	if err != nil || attempts != 2 || len(got) != 1 || got[0] != want {
		t.Fatalf("after %d attempts got %v, %v, want only %v after two attempts", attempts, got, err, want)
	}
}

func TestSurfaceFormatQueryFailure(t *testing.T) {
	for _, tc := range []struct {
		result       vulkan_const.Result
		wantAttempts int
	}{
		{vulkan_const.Incomplete, 3},
		{vulkan_const.ErrorSurfaceLost, 1},
	} {
		attempts := 0
		query := func(_ vk.PhysicalDevice, _ vk.Surface, count *uint32, out *vk.SurfaceFormat) vulkan_const.Result {
			if out == nil {
				*count = 1
				return vulkan_const.Success
			}
			attempts++
			return tc.result
		}
		got, err := querySurfaceList(nil, 0, "surface format", query)
		if err == nil || got != nil || attempts != tc.wantAttempts {
			t.Errorf("result %v: got %v, %v after %d attempts, want failure after %d", tc.result, got, err, attempts, tc.wantAttempts)
		}
	}
}

func TestSwapchainColorSpaces(t *testing.T) {
	rgba := vk.SurfaceFormat{Format: vulkan_const.FormatR8g8b8a8Unorm, ColorSpace: vulkan_const.ColorSpaceSrgbNonlinear}
	bgra := vk.SurfaceFormat{Format: vulkan_const.FormatB8g8r8a8Unorm, ColorSpace: vulkan_const.ColorSpaceSrgbNonlinear}
	pass := vk.SurfaceFormat{Format: rgba.Format, ColorSpace: vulkan_const.ColorSpacePassThrough}
	hdr := vk.SurfaceFormat{Format: vulkan_const.FormatA2b10g10r10UnormPack32, ColorSpace: vulkan_const.ColorSpaceHdr10St2084}
	var inst GPUInstance
	var chain GPUSwapChain
	for _, tc := range []struct {
		pairs []vk.SurfaceFormat
		want  gpu_types.Format
	}{
		{[]vk.SurfaceFormat{bgra, rgba, pass}, gpu_types.FormatR8g8b8a8Unorm},
		{[]vk.SurfaceFormat{pass, bgra}, gpu_types.FormatB8g8r8a8Unorm},
	} {
		d := GPUPhysicalDevice{SurfaceFormats: inst.surfaceFormats(tc.pairs)}
		if len(d.SurfaceFormats) == 0 {
			t.Fatalf("no usable pairs in %v", tc.pairs)
		}
		if got := chain.SelectSurfaceFormat(&d); got.Format != tc.want || got.ColorSpace != gpu_types.ColorSpaceSrgbNonlinear {
			t.Errorf("from %v chose %v", tc.pairs, got)
		}
	}
	if got := inst.surfaceFormats([]vk.SurfaceFormat{pass, hdr}); len(got) != 0 {
		t.Errorf("accepted a color space without its extension: %v", got)
	}
	inst.extendedColorSpace = true
	var want []gpu_types.SurfaceFormat
	if runtime.GOOS == "windows" || runtime.GOOS == "linux" {
		want = []gpu_types.SurfaceFormat{
			{Format: gpu_types.FormatR8g8b8a8Unorm, ColorSpace: gpu_types.ColorSpacePassThrough},
			{Format: gpu_types.FormatA2b10g10r10UnormPack32, ColorSpace: gpu_types.ColorSpaceHdr10St2084},
		}
	}
	unknown := vk.SurfaceFormat{Format: rgba.Format, ColorSpace: vulkan_const.ColorSpace(0x7fffffff)}
	if got := inst.surfaceFormats([]vk.SurfaceFormat{unknown, pass, hdr}); !slices.Equal(got, want) {
		t.Errorf("with extension got %v, want %v", got, want)
	}
}

func TestPresentModeSelection(t *testing.T) {
	const fifo, mailbox, immediate = gpu_types.PresentModeFifo, gpu_types.PresentModeMailbox, gpu_types.PresentModeImmediate
	type modes = []gpu_types.PresentMode
	for _, tc := range []struct {
		list                        modes
		auto, off, requestedMailbox gpu_types.PresentMode
	}{
		{modes{fifo}, fifo, fifo, fifo},
		{modes{fifo, immediate}, immediate, immediate, fifo},
		{modes{immediate, fifo, gpu_types.PresentModeFifoRelaxed}, immediate, immediate, fifo},
		{modes{fifo, mailbox}, mailbox, mailbox, mailbox},
		{modes{fifo, mailbox, immediate}, mailbox, immediate, mailbox},
		{modes{mailbox, fifo, immediate}, mailbox, immediate, mailbox},
		{modes{mailbox, immediate, fifo}, mailbox, immediate, mailbox},
		{modes{-1, fifo, fifo, gpu_types.PresentModeFifoRelaxed}, fifo, fifo, fifo},
	} {
		for range 2 {
			for request, want := range map[display.PresentMode]gpu_types.PresentMode{
				display.PresentModeAuto: tc.auto, display.PresentModeMailbox: tc.requestedMailbox,
				display.PresentModeNoVSync: tc.off, display.PresentModeVSync: fifo,
			} {
				got, err := selectPresentMode(request, tc.list)
				if err != nil || got != want {
					t.Fatalf("request %v modes %v: got %v, %v, want %v", request, tc.list, got, err, want)
				}
			}
			slices.Reverse(tc.list)
		}
	}
	for _, list := range []modes{nil, {-1}, {gpu_types.PresentModeFifoRelaxed}} {
		if _, err := selectPresentMode(display.PresentModeAuto, list); err == nil {
			t.Fatalf("accepted invalid list %v", list)
		}
	}
}

func TestAutoPresentationWithoutMailbox(t *testing.T) {
	var d GPUDevice
	d.presentation.init(display.PresentModeAuto)
	d.PhysicalDevice.PresentModes = []gpu_types.PresentMode{gpu_types.PresentModeFifo, gpu_types.PresentModeImmediate}
	chain := &d.LogicalDevice.SwapChain
	chain.Handle = 1
	chain.Extent = matrix.Vec2i{640, 480}
	chain.presentMode = chain.SelectPresentMode(&d.PhysicalDevice)
	if chain.presentMode != gpu_types.PresentModeImmediate || d.needsSwapChain(640, 480) {
		t.Fatal("Auto did not select the available Immediate mode at startup")
	}
	if err := d.SetPresentMode(display.PresentModeMailbox); err != nil || !d.needsSwapChain(640, 480) {
		t.Fatal("an explicit Mailbox preference should switch to FIFO")
	}
	chain.presentMode = gpu_types.PresentModeFifo
	d.presentation.finish(display.PresentModeMailbox, chain.policy(), nil)
	if err := d.SetPresentMode(display.PresentModeAuto); err != nil || !d.needsSwapChain(640, 480) {
		t.Fatal("returning to Auto should switch back to Immediate")
	}
}

func TestPresentationRequestAndSurfaceChange(t *testing.T) {
	var d, other GPUDevice
	if err := other.SetPresentMode(display.PresentModeAuto); err == nil || other.PresentationStatus().Supported {
		t.Fatal("unsupported renderer accepted a request")
	}
	other.presentation.init(255)
	d.presentation.init(display.PresentModeAuto)
	chain := &d.LogicalDevice.SwapChain
	chain.Handle = 1
	chain.Extent = matrix.Vec2i{640, 480}
	chain.presentMode = gpu_types.PresentModeMailbox
	d.PhysicalDevice.PresentModes = []gpu_types.PresentMode{gpu_types.PresentModeFifo, gpu_types.PresentModeMailbox}
	set := func(mode display.PresentMode) {
		t.Helper()
		if err := d.SetPresentMode(mode); err != nil {
			t.Fatal(err)
		}
	}
	set(display.PresentModeVSync)
	set(display.PresentModeNoVSync)
	if d.needsSwapChain(640, 480) {
		t.Fatal("fallback should reuse current Mailbox chain")
	}
	s := d.PresentationStatus()
	if s.Pending || s.Active != display.PresentationMailbox || s.Requested != display.PresentModeNoVSync {
		t.Fatalf("fallback lost preference: %+v", s)
	}
	if err := d.SetPresentMode(255); err == nil || d.PresentationStatus() != s {
		t.Fatal("invalid request changed status")
	}
	set(s.Requested)
	if d.PresentationStatus().Pending || !d.needsSwapChain(800, 600) {
		t.Fatal("repeated request or resize mishandled")
	}
	d.invalidateSwapChain()
	if !d.needsSwapChain(640, 480) || d.PresentationStatus().Active != display.PresentationNone {
		t.Fatal("out-of-date chain must be replaced even if size and mode match")
	}
	chain.CopyAndReset()
	d.presentation.invalidate()
	s = d.PresentationStatus()
	if !d.needsSwapChain(640, 480) || !s.Pending || s.Active != display.PresentationNone {
		t.Fatalf("invalid surface: %+v", s)
	}
	mode, err := selectPresentMode(s.Requested, []gpu_types.PresentMode{gpu_types.PresentModeImmediate, gpu_types.PresentModeFifo})
	if err != nil || mode != gpu_types.PresentModeImmediate {
		t.Fatal(mode, err)
	}
	if other.PresentationStatus().Requested != display.PresentModeAuto {
		t.Fatal("invalid initial value or shared state")
	}
}

type testPresenter struct {
	apply func()
	err   error
}

func (*testPresenter) ConfigurePresentation(display.PresentMode) display.PresentationPolicy {
	return display.PresentationDXGIFlip
}
func (p *testPresenter) End() error {
	if p.apply != nil {
		p.apply()
	}
	return p.err
}

func TestPresentationFailureAndSupersededRequest(t *testing.T) {
	var d GPUDevice
	d.presentation.init(display.PresentModeVSync)
	d.presentation.finish(display.PresentModeVSync, display.PresentationDXGIVSync, nil)
	if err := d.SetPresentMode(display.PresentModeMailbox); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("present failed")
	if err := d.presentFrame(&testPresenter{err: failure}); err != failure {
		t.Fatal(err)
	}
	if s := d.PresentationStatus(); s.LastError != failure || s.Active != display.PresentationDXGIVSync || s.Pending {
		t.Fatalf("false success: %+v", s)
	}
	if err := d.SetPresentMode(display.PresentModeMailbox); err != nil {
		t.Fatal(err)
	}
	if err := d.presentFrame(&testPresenter{apply: func() {
		if err := d.SetPresentMode(display.PresentModeVSync); err != nil {
			t.Fatal(err)
		}
	}}); err != nil {
		t.Fatal(err)
	}
	if s := d.PresentationStatus(); !s.Pending || s.Requested != display.PresentModeVSync || s.Active != display.PresentationDXGIFlip || s.LastError != nil {
		t.Fatalf("lost newer request: %+v", s)
	}
}
