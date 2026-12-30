/******************************************************************************/
/* gpu_swap_chain.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/display"
	"kaijuengine.com/klib"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
)

type GPUSwapChain struct {
	presentNearest bool
	renderPercent  int
	requested      display.PresentMode
	presentMode    gpu_types.PresentMode
	outOfDate      bool
	fitted         *Texture
	fittedActive   bool
	gpu_types.GpuHandle
	Images                   []TextureId
	lastFormat               gpu_types.Format
	Extent                   matrix.Vec2i
	Depth                    TextureId
	Color                    TextureId
	FrameBuffers             []gpu_types.FrameBuffer
	clearColorOverride       matrix.Color
	hasClearColorOverride    bool
	renderPass               *RenderPass
	renderFinishedSemaphores []gpu_types.Semaphore
	imageSemaphores          [maxFramesInFlight]gpu_types.Semaphore
	renderFences             [maxFramesInFlight]gpu_types.Fence
}

// renderExtent sizes the shared intermediate attachments. Extent is always
// the native surface size, including during resize and screenshot readback.
func (g *GPUSwapChain) renderExtent() matrix.Vec2i {
	if n := g.renderPercent; n >= 25 && n < 100 {
		pixels := func(v int32) int32 { return max(1, int32((int64(v)*int64(n)+50)/100)) }
		return matrix.Vec2i{pixels(g.Extent.Width()), pixels(g.Extent.Height())}
	}
	return g.Extent
}

// UI materials can load between Android's TERM_WINDOW and INIT_WINDOW.
// Attachment creation needs the last drawable format and dimensions even
// after the surface images themselves have been released.
func (g *GPUSwapChain) attachmentFormat() gpu_types.Format {
	if len(g.Images) > 0 {
		return g.Images[0].Format
	}
	return g.lastFormat
}

func (g *GPUSwapChain) CopyAndReset() GPUSwapChain {
	cpy := *g
	*g = GPUSwapChain{
		renderPercent:         cpy.renderPercent,
		Extent:                cpy.Extent,
		lastFormat:            cpy.attachmentFormat(),
		clearColorOverride:    cpy.clearColorOverride,
		hasClearColorOverride: cpy.hasClearColorOverride,
		renderPass:            cpy.renderPass,
	}
	return cpy
}

// DefaultSwapChainClearColor returns the engine's built-in presented
// background color used before a game supplies its own.
func DefaultSwapChainClearColor() matrix.Color {
	return matrix.ColorDarkBG()
}

// SetClearColor stores the clear color used by final swap-chain presentation
// passes and applies it to the existing swap-chain render pass.
func (g *GPUSwapChain) SetClearColor(color matrix.Color) {
	g.clearColorOverride = color
	g.hasClearColorOverride = true
	if g.renderPass != nil {
		g.renderPass.setClearColor(color)
	}
}

// ClearColor returns the configured clear color, or the engine default when no
// override has been set.
func (g *GPUSwapChain) ClearColor() matrix.Color {
	if color, ok := g.ClearColorOverride(); ok {
		return color
	}
	return DefaultSwapChainClearColor()
}

// ClearColorOverride returns the explicitly configured clear color and whether
// one has been set.
func (g *GPUSwapChain) ClearColorOverride() (matrix.Color, bool) {
	return g.clearColorOverride, g.hasClearColorOverride
}

func (g *GPUSwapChain) Setup(window RenderingContainer, inst *GPUApplicationInstance, device *GPUDevice) error {
	defer tracing.NewRegion("GPUSwapChain.Setup").End()
	return g.setupImpl(window, inst, device)
}

func (g *GPUSwapChain) Destroy(device *GPUDevice) {
	defer tracing.NewRegion("GPUSwapChain.Destroy").End()
	if g.fitted != nil {
		device.LogicalDevice.FreeTexture(&g.fitted.TextureId)
	}
	device.LogicalDevice.FreeTexture(&g.Color)
	device.LogicalDevice.FreeTexture(&g.Depth)
	g.destroyImpl(device)
	*g = GPUSwapChain{}
}

func (g *GPUSwapChain) SetupImageViews(device *GPUDevice) error {
	defer tracing.NewRegion("GPUSwapChain.SetupImageViews").End()
	slog.Info("creating swap chain image views")
	return g.setupImageViewsImpl(device)
}

func (g *GPUSwapChain) CreateColor(device *GPUDevice) error {
	defer tracing.NewRegion("GPUSwapChain.CreateColor").End()
	return g.createColorImpl(device)
}

func (g *GPUSwapChain) CreateDepth(device *GPUDevice) error {
	defer tracing.NewRegion("GPUSwapChain.CreateDepth").End()
	return g.createDepthImpl(device)
}

func (g *GPUSwapChain) CreateFrameBuffer(device *GPUDevice) error {
	defer tracing.NewRegion("GPUSwapChain.CreateFrameBuffer").End()
	return g.createFrameBufferImpl(device)
}

func (g *GPUSwapChain) SelectSurfaceFormat(device *GPUPhysicalDevice) gpu_types.SurfaceFormat {
	defer tracing.NewRegion("GPUSwapChain.SelectSurfaceFormat").End()
	var targetFormat *gpu_types.SurfaceFormat = nil
	var fallbackFormat *gpu_types.SurfaceFormat = nil
	for i := range device.SurfaceFormats {
		surfFormat := &device.SurfaceFormats[i]
		switch surfFormat.Format {
		case gpu_types.FormatR8g8b8a8Srgb:
			fallbackFormat = surfFormat
		case gpu_types.FormatB8g8r8a8Unorm:
			fallbackFormat = surfFormat
		case gpu_types.FormatR8g8b8a8Unorm:
			targetFormat = surfFormat
		}
	}
	if targetFormat == nil {
		if fallbackFormat != nil {
			targetFormat = fallbackFormat
		} else {
			targetFormat = &device.SurfaceFormats[0]
		}
	}
	return *targetFormat
}

// SelectPresentMode returns the default preference, not the live swapchain
// policy. Use GPUDevice.PresentationStatus to inspect an active renderer.
func (g *GPUSwapChain) SelectPresentMode(device *GPUPhysicalDevice) gpu_types.PresentMode {
	mode, _ := selectPresentMode(display.PresentModeAuto, device.PresentModes)
	return mode
}

func selectPresentMode(request display.PresentMode, modes []gpu_types.PresentMode) (gpu_types.PresentMode, error) {
	if request == display.PresentModeNoVSync && slices.Contains(modes, gpu_types.PresentModeImmediate) {
		return gpu_types.PresentModeImmediate, nil
	}
	if request != display.PresentModeVSync && slices.Contains(modes, gpu_types.PresentModeMailbox) {
		return gpu_types.PresentModeMailbox, nil
	}
	// Auto prefers Immediate over waiting for refresh without Mailbox.
	// An explicit Mailbox request keeps its tear-free FIFO fallback.
	if request == display.PresentModeAuto && slices.Contains(modes, gpu_types.PresentModeImmediate) {
		return gpu_types.PresentModeImmediate, nil
	}
	if slices.Contains(modes, gpu_types.PresentModeFifo) {
		return gpu_types.PresentModeFifo, nil
	}
	// Vulkan requires FIFO. Never translate an incomplete query to Immediate
	// (the zero value of the low-level enumeration).
	return gpu_types.PresentModeFifo, errors.New("no compatible Vulkan presentation mode")
}

func (g *GPUSwapChain) policy() display.PresentationPolicy {
	switch g.presentMode {
	case gpu_types.PresentModeMailbox:
		return display.PresentationMailbox
	case gpu_types.PresentModeImmediate:
		return display.PresentationImmediate
	default:
		return display.PresentationFIFO
	}
}

func (g *GPUDevice) needsSwapChain(w, h int32) bool {
	chain := &g.LogicalDevice.SwapChain
	if !chain.IsValid() || chain.outOfDate || w != chain.Extent.Width() || h != chain.Extent.Height() {
		return true
	}
	status := g.PresentationStatus()
	if !status.Pending {
		return false
	}
	mode, err := selectPresentMode(status.Requested, g.PhysicalDevice.PresentModes)
	if err != nil || mode != chain.presentMode {
		return true
	}
	// Different preferences may resolve to the very same Vulkan mode.
	g.presentation.finish(status.Requested, chain.policy(), nil)
	return false
}

func (g *GPUSwapChain) SelectExtent(window RenderingContainer, device *GPUPhysicalDevice) matrix.Vec2i {
	defer tracing.NewRegion("GPUSwapChain.SelectExtent").End()
	capabilities := device.SurfaceCapabilities
	if capabilities.CurrentExtent.Width() > 0 && capabilities.CurrentExtent.Height() > 0 {
		return capabilities.CurrentExtent
	}
	if capabilities.CurrentExtent.Width() == 0 || capabilities.CurrentExtent.Height() == 0 {
		return matrix.Vec2i{0, 0}
	}
	// When currentExtent is 0xFFFFFFFF (represented as < 0 in signed int32), the extent is determined
	// by the swapchain targeting the surface, clamped to surface capabilities.
	w, h := window.GetDrawableSize()
	actualExtent := matrix.Vec2i{
		klib.Clamp(w, capabilities.MinImageExtent.Width(),
			capabilities.MaxImageExtent.Width()),
		klib.Clamp(h, capabilities.MinImageExtent.Height(),
			capabilities.MaxImageExtent.Height()),
	}
	return actualExtent
}

func (g *GPUSwapChain) SetupRenderPass(device *GPUDevice, assets assets.Database) error {
	slog.Info("creating swap chain render pass")
	rpSpec, err := assets.ReadText("swapchain.renderpass")
	if err != nil {
		return err
	}
	rp, err := NewRenderPassData(rpSpec)
	if err != nil {
		return err
	}
	compiled := rp.Compile(device)
	p, err := compiled.ConstructRenderPass(device)
	if err != nil {
		return err
	}
	g.renderPass = p
	return nil
}

func (g *GPUSwapChain) SetupSyncObjects(device *GPUDevice) error {
	defer tracing.NewRegion("GPUSwapChain.SetupSyncObjects").End()
	if len(g.Images) == 0 {
		return fmt.Errorf("cannot set up sync objects for empty swap chain")
	}
	if len(g.Images) > maxFramesInFlight {
		return fmt.Errorf("swap chain image count (%d) exceeds max frames in flight (%d)", len(g.Images), maxFramesInFlight)
	}
	g.resetSyncObjects(device)
	err := g.setupSyncObjectsImpl(device)
	if err != nil {
		g.resetSyncObjects(device)
	}
	return err
}

func (g *GPUSwapChain) resetSyncObjects(device *GPUDevice) {
	ld := &device.LogicalDevice
	for i := range g.renderFinishedSemaphores {
		if g.renderFinishedSemaphores[i].IsValid() {
			ld.dbg.remove(g.renderFinishedSemaphores[i].Handle)
			ld.DestroySemaphore(&g.renderFinishedSemaphores[i])
		}
	}
	g.renderFinishedSemaphores = g.renderFinishedSemaphores[:0]
	for i := range maxFramesInFlight {
		if g.imageSemaphores[i].IsValid() {
			ld.dbg.remove(g.imageSemaphores[i].Handle)
			ld.DestroySemaphore(&g.imageSemaphores[i])
		}
		if g.renderFences[i].IsValid() {
			ld.dbg.remove(g.renderFences[i].Handle)
			ld.DestroyFence(&g.renderFences[i])
		}
	}
}
