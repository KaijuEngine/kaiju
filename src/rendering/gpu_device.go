/******************************************************************************/
/* gpu_device.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"fmt"
	"image"
	"log/slog"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/image/draw"

	"kaijuengine.com/build"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/pooling"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/lighting"
)

type GPUDevice struct {
	frameFailure               atomic.Pointer[frameFailure]
	reversedZ                  bool
	presentation               presentationState
	rays                       *rayRenderer
	shaftsShader, postShader   *Shader
	cameraShader               *Shader
	cameraRevision             atomic.Uint64
	skyShader                  *Shader
	probeBuffers               map[*lighting.ProbeField]*residentProbeField
	shadowCapacity             int
	passes                     passScratch
	submission                 submissionScratch
	pacing                     framePacing
	timing                     atomic.Pointer[gpuTimer]
	geometry                   geometryPool
	temporalShader             *Shader
	shadowScroll               gpuShadowScroll
	static                     staticInstanceCompute
	vfx                        vfxCompute
	PhysicalDevice             GPUPhysicalDevice
	LogicalDevice              GPULogicalDevice
	Painter                    GPUPainter
	globalUniformBuffers       [maxFramesInFlight]gpu_types.Buffer
	globalUniformBuffersMemory [maxFramesInFlight]gpu_types.DeviceMemory
	globalUniforms             map[*RenderView]*globalUniformBufferSet
	descriptorGeneration       uint64
	singleTimeCommandPool      pooling.PoolGroup[CommandRecorder]
	deformUploads              deformUploadQueue
	virtualFeedback            virtualFeedback
	rvtRaster                  rvtRasterGPU
	imageWriteMu               sync.Mutex
	pendingImageWrites         []pendingImageWrite
	imageWriteRing             [maxFramesInFlight]imageWriteFrameRing
	// Render-thread drawing state; see gpu_device_drawing*.go.
	orderedUI map[*RenderView]*orderedUIPass
	// uiNodes are the UI scroll nodes captured with the frame being drawn
	// (see ui_nodes.go). Drawings.Render sets them.
	uiNodes []UINode
}

type globalUniformBufferSet struct {
	localSources  LightsForRender
	localGrid     LocalLightGrid
	localShadows  localShadowAtlas
	localDepth    localAtlasDepth
	localUploads  [maxFramesInFlight]*geometryBlock
	raster        [2]int
	targetSubrect bool
	temporal      *gpuTemporal
	request       postRequest
	camera        cameraPlan
	post          *postGPU
	grade         gradeCache
	sky           *skyGPU
	probes        *residentProbeField
	lights        viewLights
	viewUniforms
}

type viewUniforms struct {
	deviceMapped [maxFramesInFlight]unsafe.Pointer
	mapped       [maxFramesInFlight]unsafe.Pointer
	buffers      [maxFramesInFlight]gpu_types.Buffer
	memory       [maxFramesInFlight]gpu_types.DeviceMemory
}

func (g *GPUDevice) QueueCompute(buffer *ComputeShaderBuffer) {
	if buffer == nil || buffer.Shader == nil || buffer.Shader.Type != ShaderTypeCompute {
		slog.Error("QueueCompute called with non-compute shader")
		return
	}
	if err := g.QueueComputeGroups(buffer, buffer.Shader.data.WorkGroups()); err != nil {
		slog.Error("QueueCompute", "error", err)
	}
}

// QueueComputeGroups sets the dispatch dimensions independently of the
// shader's local workgroup size. QueueCompute keeps its historical default.
func (g *GPUDevice) QueueComputeGroups(buffer *ComputeShaderBuffer, groups [3]uint32) error {
	if buffer == nil || buffer.Shader == nil || buffer.Shader.Type != ShaderTypeCompute {
		return fmt.Errorf("expected a compute shader buffer")
	}
	for _, n := range groups {
		if n == 0 || n > 65535 {
			return fmt.Errorf("invalid compute workgroup count %v", groups)
		}
	}
	if g.LogicalDevice.backend != nil {
		return g.Painter.frameCompute.enqueue(buffer, groups)
	}
	buffer.lastFrame = g.Painter.currentFrame
	g.Painter.computeTasks = append(g.Painter.computeTasks, ComputeTask{
		Shader:         buffer.Shader,
		DescriptorSets: buffer.sets[:],
		WorkGroups:     groups,
	})
	return nil
}

func (g *GPUDevice) CreateSwapChain(window RenderingContainer, inst *GPUApplicationInstance) error {
	defer tracing.NewRegion("GPUDevice.CreateSwapChain").End()
	if g.LogicalDevice.SwapChain.IsValid() {
		g.LogicalDevice.WaitForRender(g)
	}
	if err := g.PhysicalDevice.refreshSurfaceCapabilitiesImpl(inst.Surface.handle); err != nil {
		return err
	}
	return g.LogicalDevice.SwapChain.Setup(window, inst, g)
}

func (g *GPUDevice) MapMemory(memory gpu_types.DeviceMemory, offset uintptr, size uintptr, flags gpu_types.MemoryFlags, out *unsafe.Pointer) error {
	defer tracing.NewRegion("GPUDevice.CreateImage").End()
	return g.mapMemoryImpl(memory, offset, size, flags, out)
}

func (g *GPUDevice) Memcopy(dst unsafe.Pointer, src []byte) int {
	defer tracing.NewRegion("GPUDevice.Memcopy").End()
	return g.memcopyImpl(dst, src)
}

func (g *GPUDevice) UnmapMemory(memory gpu_types.DeviceMemory) {
	defer tracing.NewRegion("GPUDevice.UnmapMemory").End()
	g.unmapMemoryImpl(memory)
}

func (g *GPUDevice) CreateBuffer(size uintptr, usage gpu_types.BufferUsageFlags, properties gpu_types.MemoryPropertyFlags) (gpu_types.Buffer, gpu_types.DeviceMemory, error) {
	defer tracing.NewRegion("GPUDevice.CreateBuffer").End()
	return g.createBufferImpl(size, usage, properties)
}

func (g *GPUDevice) DestroyBuffer(buffer gpu_types.Buffer) {
	defer tracing.NewRegion("GPUDevice.DestroyBuffer").End()
	g.destroyBufferImpl(buffer)
}

func (g *GPUDevice) FreeMemory(memory gpu_types.DeviceMemory) {
	defer tracing.NewRegion("GPUDevice.FreeMemory").End()
	g.freeMemoryImpl(memory)
}

func (g *GPUDevice) CreateFrameBuffer(renderPass *RenderPass, attachments []gpu_types.ImageView, width, height int32) (gpu_types.FrameBuffer, error) {
	defer tracing.NewRegion("GPULogicalDevice.CreateFrameBuffer").End()
	return g.createFrameBufferImpl(renderPass, attachments, width, height)
}

func (g *GPUDevice) DestroyFrameBuffer(frameBuffer gpu_types.FrameBuffer) {
	defer tracing.NewRegion("GPULogicalDevice.DestroyFrameBuffer").End()
	g.destroyFrameBufferImpl(frameBuffer)
}

func (g *GPUDevice) CopyBuffer(srcBuffer gpu_types.Buffer, dstBuffer gpu_types.Buffer, size uintptr) {
	defer tracing.NewRegion("GPULogicalDevice.CreateFrameBuffer").End()
	g.copyBufferImpl(srcBuffer, dstBuffer, size)
}

// SceneRasterSize reports the active scene pass dimensions for a captured view.
// Query on the render thread after presentation.
func (g *GPUDevice) SceneRasterSize(view *RenderView) (int, int) {
	if state := g.globalUniformsForView(view); state != nil && state.raster[0] > 0 {
		return state.raster[0], state.raster[1]
	}
	e := g.LogicalDevice.SwapChain.renderExtent()
	return int(e.Width()), int(e.Height())
}

func (g *GPUDevice) Screenshot() ([]byte, error) {
	defer tracing.NewRegion("GPUDevice.Screenshot").End()
	if err := g.FrameError(); err != nil {
		return nil, err
	}
	if b := g.LogicalDevice.backend; b != nil {
		pixels, _, _, err := b.ScreenshotRGBA()
		return pixels, err
	}
	s := &g.LogicalDevice.SwapChain
	if !s.IsValid() || len(s.Images) == 0 {
		return nil, fmt.Errorf("cannot capture screenshot without a valid swap chain")
	}
	// Present releases the acquired image to the window system. Read the
	// renderer-owned source of the final blit instead. Target views run
	// first, so the swapchain view leaves its composite in this attachment.
	pass := g.LogicalDevice.renderPassCache[combineRenderPassName]
	if pass == nil || len(pass.textures) == 0 {
		return nil, fmt.Errorf("no composited frame available for screenshot")
	}
	color := &pass.textures[0]
	if s.fittedActive {
		color = s.fitted
	}
	id := &color.TextureId
	size := s.renderExtent()
	if !id.IsValid() || id.Width != int(size.X()) || id.Height != int(size.Y()) || id.Format != s.Images[0].Format {
		return nil, fmt.Errorf("screenshot composite does not match the current swap chain")
	}
	pixels, err := g.TextureRead(color)
	if err != nil || size == s.Extent {
		return pixels, err
	}
	// Mirror the final filtered presentation blit only when a capture is
	// requested. The normal frame needs no additional surface-sized copy.
	return s.scaleScreenshot(pixels, size)
}

func (s *GPUSwapChain) scaleScreenshot(pixels []byte, size matrix.Vec2i) ([]byte, error) {
	w, h := int(size.X()), int(size.Y())
	if w < 1 || h < 1 || len(pixels) != w*h*4 {
		return nil, fmt.Errorf("expected a 32-bit screenshot for %dx%d composite", w, h)
	}
	src := image.RGBA{Pix: pixels, Rect: image.Rect(0, 0, w, h), Stride: w * 4}
	dst := image.NewRGBA(image.Rect(0, 0, int(s.Extent.X()), int(s.Extent.Y())))
	var filter draw.Scaler = draw.ApproxBiLinear
	if s.presentNearest {
		filter = draw.NearestNeighbor
	}
	filter.Scale(dst, dst.Rect, &src, src.Rect, draw.Src, nil)
	return dst.Pix, nil
}

// ScreenshotRGBA captures the last presented frame and returns its pixels in
// canonical R,G,B,A byte order regardless of the swap chain's native channel
// order. The swap chain may present in BGRA (e.g. Metal/MoltenVK on macOS), in
// which case Screenshot's raw bytes are B,G,R,A; this normalizes them so the
// result can be fed straight into image.RGBA / image/png without swapping the
// red and blue channels.
func (g *GPUDevice) ScreenshotRGBA() ([]byte, error) {
	defer tracing.NewRegion("GPUDevice.ScreenshotRGBA").End()
	pixels, err := g.Screenshot()
	if err != nil {
		return nil, err
	}
	if g.swapChainIsBGRA() {
		swapRB(pixels)
	}
	return pixels, nil
}

// swapChainIsBGRA reports whether the presented swap-chain images use a BGRA
// channel order. All swap-chain images share the single selected surface
// format, so the first image is representative.
func (g *GPUDevice) swapChainIsBGRA() bool {
	s := &g.LogicalDevice.SwapChain
	if len(s.Images) == 0 {
		return false
	}
	switch s.Images[0].Format {
	case gpu_types.FormatB8g8r8a8Unorm, gpu_types.FormatB8g8r8a8Srgb:
		return true
	default:
		return false
	}
}

// swapRB swaps the red and blue channels of tightly-packed 4-bytes-per-pixel
// data in place, converting between BGRA and RGBA orderings.
func swapRB(pixels []byte) {
	for i := 0; i+3 < len(pixels); i += 4 {
		pixels[i], pixels[i+2] = pixels[i+2], pixels[i]
	}
}

func (g *GPUDevice) createGlobalUniforms() error {
	slog.Info("creating global uniform buffers")
	g.globalUniforms = make(map[*RenderView]*globalUniformBufferSet)
	state, err := g.createGlobalUniformBufferSet()
	if err != nil {
		return err
	}
	g.globalUniforms[nil] = state
	g.globalUniformBuffers = state.buffers
	g.globalUniformBuffersMemory = state.memory
	return nil
}

func (g *GPUDevice) createGlobalUniformBufferSet() (*globalUniformBufferSet, error) {
	state := &globalUniformBufferSet{}
	if err := g.allocateViewUniforms(&state.viewUniforms); err != nil {
		return nil, err
	}
	return state, nil
}

func (g *GPUDevice) allocateViewUniforms(state *viewUniforms) error {
	// The editor composite reads a 64-byte extension. The regular scene
	// shaders and the game upload only the original GlobalShaderData prefix.
	bufferSize := globalUniformBytes
	if build.Editor {
		bufferSize = viewportUniformBytes
	}
	for i := range g.LogicalDevice.SwapChain.Images {
		b, m, err := g.CreateBuffer(bufferSize, gpu_types.BufferUsageUniformBufferBit|gpu_types.BufferUsageStorageBufferBit,
			gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
		if err != nil {
			g.destroyViewUniforms(state)
			return err
		}
		state.buffers[i] = b
		state.memory[i] = m
		if err = g.MapMemory(m, 0, bufferSize, 0, &state.mapped[i]); err != nil {
			g.destroyViewUniforms(state)
			return err
		}
		state.stageUniforms(i)
	}
	return nil
}

func (g *GPUDevice) invalidateDescriptorCache() {
	g.descriptorGeneration++
}

func (g *GPUDevice) destroyGlobalUniforms() {
	clear(g.static.shadows[:])
	g.static.feedbackFrame = 0
	clear(g.passes.shadowCache[:])
	g.shadowScroll.destroy(g)
	if g.rays != nil {
		g.rays.destroy(g)
	}
	for _, state := range g.globalUniforms {
		g.destroyGlobalUniformBufferSet(state)
	}
	if g.skyShader != nil {
		g.destroyShaderHandleImpl(g.skyShader.RenderId)
		g.skyShader = nil
	}
	for _, shader := range []*Shader{g.shaftsShader, g.postShader, g.cameraShader, g.temporalShader} {
		if shader != nil {
			g.destroyShaderHandleImpl(shader.RenderId)
		}
	}
	g.shaftsShader, g.postShader, g.cameraShader = nil, nil, nil
	g.temporalShader = nil
	g.globalUniforms = nil
	g.globalUniformBuffers = [maxFramesInFlight]gpu_types.Buffer{}
	g.globalUniformBuffersMemory = [maxFramesInFlight]gpu_types.DeviceMemory{}
	g.invalidateDescriptorCache()
}

func (g *GPUDevice) destroyGlobalUniformBufferSet(state *globalUniformBufferSet) {
	if state == nil {
		return
	}
	g.releaseSky(state, false)
	g.releaseProbeField(state, false)
	state.localDepth.destroy(g)
	for _, b := range state.localUploads {
		if b != nil {
			b.destroy(g)
		}
	}
	g.releaseTemporal(state, false)
	g.releasePost(state, false)
	g.destroyViewUniforms(&state.viewUniforms)
}

func (g *GPUDevice) destroyViewUniforms(state *viewUniforms) {
	for i := range maxFramesInFlight {
		if state.mapped[i] != nil {
			g.UnmapMemory(state.memory[i])
			state.mapped[i] = nil
			state.deviceMapped[i] = nil
		}
		if state.buffers[i].IsValid() {
			g.DestroyBuffer(state.buffers[i])
			state.buffers[i].Reset()
		}
		if state.memory[i].IsValid() {
			g.FreeMemory(state.memory[i])
			state.memory[i].Reset()
		}
	}
}

func (g *GPUDevice) DestroyRenderViewResources(view *RenderView) {
	defer tracing.NewRegion("GPUDevice.DestroyRenderViewResources").End()
	if g == nil || view == nil || g.globalUniforms == nil {
		return
	}
	if state, ok := g.globalUniforms[view]; ok {
		if g.LogicalDevice.backend == nil {
			g.deferGlobalUniformBufferSetDestroy(state)
		}
		delete(g.globalUniforms, view)
	}
}

func (g *GPUDevice) deferGlobalUniformBufferSetDestroy(state *globalUniformBufferSet) {
	if state == nil {
		return
	}
	g.releaseSky(state, true)
	g.releaseProbeField(state, true)
	state.localDepth.retire(g)
	for _, b := range state.localUploads {
		if b != nil {
			g.LogicalDevice.retireGeometryBlock(b)
		}
	}
	g.releaseTemporal(state, true)
	g.releasePost(state, true)
	g.retireViewUniforms(&state.viewUniforms)
}

func (g *GPUDevice) retireViewUniforms(state *viewUniforms) {
	pd := bufferTrash{delay: maxFramesInFlight + 1}
	for i := range maxFramesInFlight {
		if state.mapped[i] != nil {
			g.UnmapMemory(state.memory[i])
			state.mapped[i] = nil
			state.deviceMapped[i] = nil
		}
		pd.buffers[i] = state.buffers[i]
		pd.memories[i] = state.memory[i]
	}
	g.LogicalDevice.bufferTrash.Add(pd)
}

func (g *GPUDevice) globalUniformsForView(view *RenderView) *globalUniformBufferSet {
	if state := g.globalUniforms[view]; state != nil {
		return state
	}
	if view != nil && view.Name() == DefaultRenderViewName {
		return g.globalUniforms[nil]
	}
	return nil
}

// The current frame's fence has signaled. Keep the storage alive for the
// entire submission, including local depth draws and transparent receivers.
func (g *GPUDevice) uploadLocalGrid(view *RenderView) error {
	state := g.globalUniformsForView(view)
	if state == nil {
		return fmt.Errorf("missing light grid for view")
	}
	words := state.localGrid.Words
	size := max(64, len(words)*4)
	if limit := g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange; limit > 0 && uint64(size) > uint64(limit) {
		return fmt.Errorf("light grid needs %d bytes, storage buffer limit is %d", size, limit)
	}
	block := g.motionUpload(&state.localUploads, size, gpu_types.BufferUsageStorageBufferBit)
	if block == nil {
		return fmt.Errorf("unable to allocate %d bytes for light grid", size)
	}
	dst := unsafe.Slice((*uint32)(unsafe.Pointer(&block.mapped[0])), size/4)
	clear(dst[copy(dst, words):])
	return nil
}

func (g *GPUDevice) ensureGlobalUniformsForView(view *RenderView) (*globalUniformBufferSet, error) {
	if state := g.globalUniformsForView(view); state != nil {
		return state, nil
	}
	if g.globalUniforms == nil {
		g.globalUniforms = make(map[*RenderView]*globalUniformBufferSet)
	}
	if g.LogicalDevice.backend != nil {
		state := new(globalUniformBufferSet)
		state.mapped[0] = unsafe.Pointer(new(viewportShaderData))
		g.globalUniforms[view] = state
		return state, nil
	}
	state, err := g.createGlobalUniformBufferSet()
	if err != nil {
		return nil, err
	}
	g.globalUniforms[view] = state
	return state, nil
}

func (g *GPUDevice) globalUniformBuffer(view *RenderView, frame int, overlay bool) (gpu_types.Buffer, error) {
	state, err := g.ensureGlobalUniformsForView(view)
	if err != nil {
		return gpu_types.Buffer{}, err
	}
	// Gizmos and markers are composited after the opaque resolve. Keep
	// their raster positions aligned with picking throughout the cycle.
	if t := state.temporal; overlay && t != nil && t.active {
		if t.overlay == nil {
			buffers := new(viewUniforms)
			if err := g.allocateViewUniforms(buffers); err != nil {
				return gpu_types.Buffer{}, err
			}
			t.overlay = buffers
		}
		if !t.overlayPrepared {
			dst := (*GlobalShaderData)(t.overlay.mapped[frame])
			*dst = *(*GlobalShaderData)(state.mapped[frame])
			dst.Projection = t.key.projection
			dst.ScreenSize = t.key.viewSize
			t.overlayPrepared = true
		}
		return t.overlay.buffers[frame], nil
	}
	return state.buffers[frame], nil
}

func (g *GPUDevice) beginSingleTimeCommands() *CommandRecorder {
	defer tracing.NewRegion("GPUDevice.beginSingleTimeCommands").End()
	return g.beginSingleTimeCommandsImpl()
}

func (g *GPUDevice) endSingleTimeCommands(cmd *CommandRecorder) {
	defer tracing.NewRegion("GPUDevice.endSingleTimeCommands").End()
	g.endSingleTimeCommandsImpl(cmd)
}

type frameFailure struct{ err error }

// FrameError reports a terminal renderer error. A device lost during a
// frame must still be destroyed, but cannot accept another submission.
func (g *GPUDevice) FrameError() error {
	if f := g.frameFailure.Load(); f != nil {
		return f.err
	}
	return nil
}

func (g *GPUDevice) SwapFrame(window RenderingContainer, inst *GPUApplicationInstance, width, height int32) bool {
	if g.FrameError() != nil {
		return false
	}
	if b := g.LogicalDevice.backend; b != nil {
		var err error
		if presenter, ok := b.(framePresenter); ok {
			err = g.presentFrame(presenter)
		} else {
			err = b.End()
		}
		if r := g.rays; r != nil {
			if err != nil {
				r.effects.resetHistory()
				r.indirect.resetHistory()
			} else {
				r.effects.submitted()
				r.indirect.submitted()
			}
		}
		for _, state := range g.globalUniforms {
			if t := state.temporal; t != nil {
				t.recorded = t.recorded && err == nil
				t.submitted()
				t.recorded = false
			}
		}
		if err != nil {
			clear(g.passes.shadowCache[:])
			slog.Error("Failed to present frame", "error", err)
			return false
		}
		return true
	}
	defer tracing.NewRegion("Vulkan.SwapFrame").End()
	if !g.LogicalDevice.SwapChain.IsValid() {
		return false
	}
	if len(g.Painter.writtenCommands) == 0 || !g.swapFrameImpl(window, inst, width, height) {
		// An abandoned acquire can leave a signaled binary semaphore, a
		// reset fence with no submission, or an unconsumed present signal.
		// Rebuild the whole set before waiting on this frame slot again.
		g.invalidateSwapChain()
		return false
	}
	return true
}

func (g *GPUDevice) ReadyFrame(inst *GPUApplicationInstance, window RenderingContainer, camera cameras.Camera, uiCamera cameras.Camera, lights LightsForRender, runtime float32, views []RenderViewFrame) bool {
	if g.FrameError() != nil {
		return false
	}
	if b := g.LogicalDevice.backend; b != nil {
		w, h := window.GetDrawableSize()
		if w <= 0 || h <= 0 {
			return false
		}
		g.LogicalDevice.SwapChain.Extent = matrix.Vec2i{w, h}
		if err := g.updateGlobalUniformBuffers(views, camera, uiCamera, lights, runtime); err != nil {
			slog.Error("Updating view uniforms", "backend", g.Backend(), "error", err)
			return false
		}
		c := g.SwapChainClearColor()
		g.executeFrameCompute()
		if err := b.Begin(int(w), int(h), [4]float32{float32(c[0]), float32(c[1]), float32(c[2]), float32(c[3])}, g.timing.Load()); err != nil {
			slog.Error("Failed to begin frame", "error", err)
			return false
		}
		return true
	}
	defer tracing.NewRegion("Vulkan.ReadyFrame").End()
	if g.Painter.caches != nil {
		g.Painter.caches.TextureCache().virtual.configure(views)
	}
	return g.readyFrameImpl(inst, window, camera, uiCamera, lights, runtime, views)
}

func (g *GPUDevice) updateGlobalUniformBuffers(views []RenderViewFrame, camera cameras.Camera, uiCamera cameras.Camera, lights LightsForRender, runtime float32) error {
	for view := range renderViewsForGlobalUniforms(views) {
		if err := g.updateGlobalUniformBufferForView(view, camera, uiCamera, lights, runtime); err != nil {
			return err
		}
	}
	return nil
}

func renderViewsForGlobalUniforms(views []RenderViewFrame) func(func(RenderViewFrame) bool) {
	return func(yield func(RenderViewFrame) bool) {
		hasLiveViews := false
		for i := range views {
			if views[i].IsDestroyed() {
				continue
			}
			hasLiveViews = true
			if views[i].IsEnabled() && !yield(views[i]) {
				return
			}
		}
		if !hasLiveViews {
			yield(RenderViewFrame{})
		}
	}
}

// Use the existing direct-to-subrectangle path. Only the 3D passes and
// their composite shrink. Picking and the editor UI have separate passes.
func (g *GPUDevice) stagePreviewRaster(v RenderViewFrame, w, h, width, height int) (int, int, bool) {
	d := v.Options.viewportDisplay()
	if d == nil || !d.reduced || v.ViewMode() != RenderViewModeNormal ||
		v.Target() == nil || v.SceneSize.X != 0 || v.SceneSize.Y != 0 ||
		w <= 0 || h <= 0 || width <= 0 || height <= 0 ||
		(g.rays != nil && (g.rays.forced || g.rays.software == nil)) {
		return w, h, false
	}
	return min(width, (2*w+1)/3), min(height, (2*h+1)/3), true
}

// Small world textures can use a subrectangle of the shared Vulkan
// attachments. Keep four samples per axis, the original projection and
// full-size shadow maps. Only the final blit changes the output size.
func (v RenderViewFrame) targetRaster(w, h, width, height int) (int, int, bool) {
	const scale = 4
	o := &v.Options
	p := &o.Lighting
	if v.Target() == nil || w <= 0 || h <= 0 || w > width/scale || h > height/scale ||
		v.LayerMask() != RenderLayerWorld || !v.hasSky() || o.NativeUI || o.viewportDisplay() != nil ||
		o.TemporalAA || v.SceneSize.X != 0 || v.SceneSize.Y != 0 || p.RayTracing.Enabled ||
		!p.Post.BypassPasses || (p.Debug != "" && p.Debug != "off") ||
		(p.Post.Enabled && (p.Post.AutoExposure || p.Post.Bloom > 0)) {
		return w, h, false
	}
	return scale * w, scale * h, true
}

func (g *GPUDevice) updateGlobalUniformBufferForView(view RenderViewFrame, camera cameras.Camera, uiCamera cameras.Camera, lights LightsForRender, runtime float32) error {
	defer tracing.NewRegion("Vulkan.updateGlobalUniformBuffer").End()
	ld := &g.LogicalDevice
	extent := ld.SwapChain.renderExtent()
	screenSize := matrix.Vec2{matrix.Float(extent.Width()), matrix.Float(extent.Height())}
	if !view.IsDestroyed() {
		if target := view.Target(); target != nil {
			w, h := target.Size()
			screenSize = matrix.Vec2{matrix.Float(w), matrix.Float(h)}
		}
	}
	state, err := g.ensureGlobalUniformsForView(view.Key())
	if err != nil {
		return err
	}
	viewCamera := renderViewCameraForGlobals(view, camera)
	pixels := cameras.LayoutOf(viewCamera)
	state.targetSubrect = false
	reduced := false
	if ld.backend == nil && view.Target() != nil && !pixels.Active() && !view.IsDestroyed() &&
		view.View.GeometryView() == GeometryShaded && !view.View.GeometryFrozen() {
		width, height := int(extent.Width()), int(extent.Height())
		w, h := int(screenSize[0]), int(screenSize[1])
		w, h, reduced = g.stagePreviewRaster(view, w, h, width, height)
		ok := reduced
		if reduced {
			view.Options.TemporalAA = false
		} else {
			w, h, ok = view.targetRaster(w, h, width, height)
		}
		if ok {
			screenSize = matrix.Vec2{matrix.Float(w), matrix.Float(h)}
			state.targetSubrect = true
		}
	}
	if view.Options.NativeUI {
		uiCamera = viewCamera
	}
	profile := view.Options.Lighting
	viewCamera = state.lights.profileCamera.configure(viewCamera, profile, g.shadowCapacity)
	state.lights.sunOverride = matrix.Vec3{}
	if profile.OverrideSun {
		state.lights.sunOverride = profile.Sun()
	}
	lights = view.Options.localLights(lights)
	if view.Options.UIIsolation || view.Options.NativeUI {
		lights = LightsForRender{}
	}
	state.localSources = lights
	lights = state.localGrid.Legacy(viewCamera, lights)
	state.lights.atmosphere.prepare(profile, matrix.Float(runtime), lights, &state.lights.sunOverride)
	viewLights := state.lights.captureGrid(viewCamera, lights, view.incrementalShadowView())
	ubo := globalShaderDataForCamera(viewCamera, uiCamera, viewLights, runtime, screenSize)
	if g.reversedZ {
		if viewCamera != nil {
			ubo.Projection = rasterProjection(viewCamera, true)
		}
		if uiCamera != nil {
			ubo.UIProjection = rasterProjection(uiCamera, true)
		}
	}
	if pixels.Active() && !view.Options.NativeUI {
		// Fit the world within the game area. UI keeps its independent projection.
		r := pixels.Rect()
		ubo.PixelRect = r
		ubo.Projection[matrix.Mat4x0y0] *= r[2] - r[0]
		ubo.Projection[matrix.Mat4x1y1] *= r[3] - r[1]
		ubo.Projection[matrix.Mat4x0y3] += r[0] + r[2] - 1
		ubo.Projection[matrix.Mat4x1y3] += r[1] + r[3] - 1
	}
	if view.Options.OverrideShaderTime {
		ubo.Time = float32(view.Options.ShaderTime)
	}
	state.request = postRequest{}
	if state.post != nil {
		state.post.recorded = false
	}
	if view.hasSky() {
		state.request = postRequest{
			meter:    profile.Post.Enabled && profile.Post.AutoExposure,
			bloom:    profile.Post.Enabled && profile.Post.Bloom > 0,
			revision: view.Options.temporalRevision,
		}
		env := view.Options.Sky
		if env.Exposure <= 0 {
			env = SkyEnvironment{Exposure: 1, Transmission: .3, Zenith: matrix.Vec3{.15, .18, .24}, Horizon: matrix.Vec3{.25, .26, .28}, Ground: matrix.Vec3{.07, .06, .05}}
		}
		ubo.setSky(env)
		if view.Options.SkyLightOnly && view.Options.skyKey == nil {
			ubo.setSkyKey(env)
		}
		state.lights.atmosphere.apply(&ubo)
		state.grade.apply(&ubo, profile)
		indirect := view.Options.IndirectLighting
		ubo.SceneIndirect = matrix.Vec4{max(0, indirect.Radius), max(0, indirect.Strength), max(0, indirect.Bounce), 0}
	}
	if ld.backend != nil && !view.GameArea.Empty() {
		screenSize = matrix.Vec2{matrix.Float(view.GameArea.Dx()), matrix.Float(view.GameArea.Dy())}
		ubo.ScreenSize = screenSize
	}
	// Use the same reconstruction kernel for exact scene sizes. With AA
	// disabled it operates on this frame alone, without projection jitter.
	if view.SceneSize.X > 0 && view.SceneSize.Y > 0 {
		view.Options.TemporalScale = 1
	}
	spatial := view.SceneSize.X > 0 && view.SceneSize.Y > 0 && (view.SceneSize.X < int(screenSize[0]) || view.SceneSize.Y < int(screenSize[1]))
	temporal := view.Options.TemporalAA && view.hasSky() && view.IsEnabled() &&
		(view.Target() != nil || view.Name() == DefaultRenderViewName) &&
		viewCamera != nil && !viewCamera.IsOrthographic() &&
		view.View.GeometryView() == GeometryShaded && !view.View.GeometryFrozen()
	// A renderer without a temporal resolve must also keep the camera unjittered.
	if (spatial || temporal) && g.Backend() != BackendWebGPU {
		view.Options.TemporalAA = temporal

		if state.temporal == nil {
			state.temporal = new(gpuTemporal)
		}
		if ld.backend == nil {
			state.temporal.prepare(g, view, &ubo)
		} else {
			state.temporal.width, state.temporal.height = int(ubo.ScreenSize[0]), int(ubo.ScreenSize[1])
			state.temporal.recorded = false
			state.temporal.rigid.reset()
			state.temporal.jitter(view, &ubo)
		}
		// Tell both camera resolves when fractional surface coverage can
		// extend beyond the current G-buffer. Ordinary OIT also has alpha.
		if state.temporal.active && (state.temporal.push.valid == 1 || state.temporal.upscaling()) && ubo.SceneSky[3] > 0 {
			ubo.SceneSky[3] = 2
		}
	} else if state.temporal != nil {
		if ld.backend == nil {
			g.releaseTemporal(state, true)
		} else {
			state.temporal = nil
		}
	}
	state.raster = [2]int{int(ubo.ScreenSize[0]), int(ubo.ScreenSize[1])}
	// Two unused std140 components keep existing material layouts stable.
	if profile.MemoryMiB == 0 && g.rays != nil && (g.rays.defaults.ContactShadows || g.rays.defaults.DirectionalShadows || g.rays.defaults.indirect()) {
		// Legacy views can have a shadow-casting sun without a lighting
		// profile. Leave explicitly disabled profiles and contact reach alone.
		ubo.SceneSunRadiance[3] = matrix.Float(viewLights.directionalShadowLightIndex() + 1)
	}
	if profile.Enabled && ubo.CascadeCount > 0 {
		if idx := viewLights.directionalShadowLightIndex(); idx >= 0 {
			ubo.SceneIndirect[3] = profile.Contact
			ubo.SceneSunRadiance[3] = matrix.Float(idx + 1)
			state.request.shafts = profile.Atmosphere.ShaftsActive() && ubo.SceneSky[3] > 0 &&
				ubo.CameraPosition[3] == 0 && ubo.SceneSun[1] > 0
			if profile.Debug == "cascades" {
				ubo.SceneIndirect[3] = -1
			}
			if profile.Debug == "contact" {
				ubo.SceneIndirect[3] = -2 - profile.Contact
			}
		}
	}
	frame := g.Painter.currentFrame
	background := matrix.Vec4{0, 0, 0, 1}
	if display := view.Options.viewportDisplay(); display != nil {
		display.apply(&ubo, &state.request)
		if reduced {
			// Keep grading, fog and direct light. Avoid full-frame history,
			// metering, bloom, shafts and screen-space lighting in this preview.
			state.request = postRequest{}
			ubo.SceneIndirect = matrix.Vec4{}
		}
		if !display.environment.CameraPasses {
			// Only override this frame's copy. Keep grading and temporal resolve.
			profile.Post.BypassPasses = true
		}
		uniforms := display.uniforms
		if bg := view.Options.WorldBackground; bg[3] > 0 && uniforms.Background[3] >= 0 {
			for i := range 3 {
				uniforms.Background[i] = matrix.Float(bg[i])
			}
		}
		background = uniforms.Background
		(*viewportShaderData)(state.mapped[frame]).display = uniforms
	}
	// Keep the global shader layout stable. The signs enable metering and
	// bloom, the magnitudes locate the reduced G-buffer after reconstruction.
	if state.targetSubrect || state.temporal.upscaling() {
		ubo.Post.Runtime[0], ubo.Post.Runtime[1] = -ubo.ScreenSize[0], -ubo.ScreenSize[1]
	}
	state.camera.prepare(&ubo, &profile.Post, background)
	// Positive values select a camera output slot. A negative value
	// identifies a direct subrectangle with no temporal reconstruction.
	if state.targetSubrect {
		ubo.Post.Lens[3] = -1
	}
	if profile.RayTracing.Enabled && profile.RayTracing.Debug != 0 {
		state.camera.count = 0
	} else if ubo.SceneSky[3] > 0 && ubo.SkyTint[3] <= 0 && ubo.SceneIndirect[3] >= 0 {
		state.camera.accumulate = state.camera.canAccumulate(state.temporal, g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange)
	}
	if state.post != nil && !state.camera.enabled() && !(state.request.shafts || state.request.meter || state.request.bloom) {
		g.releasePost(state, true)
	}
	if view.Options.clusteredLighting() {
		ubo.buildLightClusters(viewCamera, viewLights)
	}
	ubo.materialLightMask()
	state.localGrid.Build(&ubo, viewCamera, state.localSources)
	// Host-coherent memory remains mapped for the slot's lifetime. The
	// frame fence has completed before this write.
	*(*GlobalShaderData)(state.mapped[frame]) = ubo
	return nil
}

func renderViewCameraForGlobals(view RenderViewFrame, fallback cameras.Camera) cameras.Camera {
	if view.IsDestroyed() {
		return fallback
	}
	if snapshot, ok := view.Camera().(*cameras.SnapshotCamera); ok {
		return snapshot
	}
	if camera, ok := view.Camera().(cameras.Camera); ok && camera != nil {
		return camera
	}
	return fallback
}
