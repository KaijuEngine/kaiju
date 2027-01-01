/******************************************************************************/
/* vk_render_pass.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"kaijuengine.com/klib"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/coordinates"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

type RenderPass struct {
	Handle       vk.RenderPass
	continuation vk.RenderPass
	atlasLoad    vk.RenderPass
	Buffer       gpu_types.FrameBuffer
	textures     []Texture
	drawInputs   []vk.DescriptorImageInfo
	sceneInputs  [2]vk.DescriptorImageInfo
	reduction    vfxReduction
	construction RenderPassDataCompiled
	subpasses    []RenderPassSubpass
	cmd          [maxFramesInFlight]CommandRecorder
	cmdSecondary [maxFramesInFlight]CommandRecorderSecondary
	viewCmds     [maxFramesInFlight][]RenderPassCommandSet
	viewCmdCount [maxFramesInFlight]int
	activeCmds   *RenderPassCommandSet
	beginInfo    vk.RenderPassBeginInfo
	timing       gpuTimingScope
	opaqueTiming gpuTimingScope
	queries      gpuDrawQueries
	currentIdx   int
	subpassIdx   int
	frame        int
}

const (
	combineRenderPassName   = "combine"
	swapChainRenderPassName = "swapchain"
)

type RenderPassSubpass struct {
	shader         *Shader
	shaderPipeline ShaderPipelineDataCompiled
	descriptorSets [maxFramesInFlight]gpu_types.DescriptorSet
	descriptorPool gpu_types.DescriptorPool
	sampledImages  []int
	renderQuad     *Mesh
	cmd            [maxFramesInFlight]CommandRecorderSecondary
}

type RenderPassCommandSet struct {
	cmd          CommandRecorder
	cmdSecondary CommandRecorderSecondary
	subpassCmds  []CommandRecorderSecondary
	// A target view records commands before the swapchain view. Its subpass
	// descriptors must remain unchanged until that command buffer is submitted.
	subpassDescriptorSets  [][maxFramesInFlight]gpu_types.DescriptorSet
	subpassDescriptorPools []gpu_types.DescriptorPool
}

func (r *RenderPass) Width() int  { return r.construction.Width }
func (r *RenderPass) Height() int { return r.construction.Height }

func (r *RenderPass) Texture(index int) *Texture { return &r.textures[index] }

func (r *RenderPass) usesSwapChainClearColor() bool {
	return r != nil && (r.construction.Name == combineRenderPassName ||
		r.construction.Name == swapChainRenderPassName)
}

func (r *RenderPass) setClearColor(color matrix.Color) bool {
	if r == nil {
		return false
	}
	return r.construction.setClearColor(color)
}

func (r *RenderPass) IsShadowPass() bool {
	// TODO:  Need another way to denote this is a shadow pass
	return isShadowPass(r.construction.Name)
}

func shadowCascadeIndex(renderPassName string) (int, bool) {
	switch renderPassName {
	case "light_offscreen":
		return 0, true
	case "light_offscreen_csm1":
		return 1, true
	case "light_offscreen_csm2":
		return 2, true
	default:
		return 0, false
	}
}

func (r *RenderPass) ExecuteSecondaryCommands() {
	rec := r.activeSecondaryCommand()
	if r.currentIdx > 0 {
		rec = r.activeSubpassCommand(r.currentIdx - 1)
	}
	rec.End()
	vk.CmdExecuteCommands(r.activePrimaryCommand().buffer, 1, &rec.buffer)
}

func (r *RenderPass) SelectOutputAttachment(device *GPUDevice) *Texture {
	sc := &device.LogicalDevice.SwapChain
	targetFormat := sc.attachmentFormat()
	var fallback *Texture
	for i := range r.construction.AttachmentDescriptions {
		a := &r.construction.AttachmentDescriptions[i]
		if (a.Image.Usage & gpu_types.ImageUsageColorAttachmentBit) != 0 {
			if fallback == nil {
				// First image is likely the better image to fall back to
				fallback = &r.textures[i]
			}
			if a.Format == targetFormat {
				return &r.textures[i]
			}
		}
	}
	// Matching image not found, search in remote connected passes
	for i := range r.construction.AttachmentDescriptions {
		a := &r.construction.AttachmentDescriptions[i]
		if a.Format == targetFormat {
			if a.Image.ExistingImage != "" {
				for _, p := range device.LogicalDevice.renderPassCache {
					if t, ok := p.findTextureByName(a.Image.ExistingImage); ok {
						return t
					}
				}
			}
		}
	}
	if fallback != nil {
		return fallback
	}
	for i := range r.textures {
		if !isDepthFormat(r.textures[i].Format.ToVulkan()) {
			slog.Error("failed to find an output color attachment for the render pass, using fallback", "renderPass", r.construction.Name)
			return &r.textures[i]
		}
	}
	return nil
}

func (r *RenderPass) SelectOutputAttachmentWithSuffix(suffix string) (*Texture, bool) {
	for i := range r.construction.AttachmentDescriptions {
		if strings.HasSuffix(r.construction.AttachmentDescriptions[i].Image.Name, suffix) {
			return &r.textures[i], true
		}
	}
	return nil, false
}

func (r *RenderPass) findTextureByName(name string) (*Texture, bool) {
	for i := range r.textures {
		if r.textures[i].Key == name {
			return &r.textures[i], true
		}
	}
	return nil, false
}

func (r *RenderPass) setupSubpass(c *RenderPassSubpassDataCompiled, device *GPUDevice, index int) error {
	r.subpasses = klib.WipeSlice(r.subpasses)
	sp := RenderPassSubpass{}
	assets := device.Painter.caches.AssetDatabase()
	// TODO:  This is copied from Material.Compile
	{
		shaderConfig, err := assets.ReadText(c.Shader)
		if err != nil {
			return err
		}
		pipeConfig, err := assets.ReadText(c.ShaderPipeline)
		if err != nil {
			return err
		}
		var pipe ShaderPipelineData
		var rawSD ShaderData
		if err := json.Unmarshal([]byte(pipeConfig), &pipe); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(shaderConfig), &rawSD); err != nil {
			return err
		}
		sp.shaderPipeline = pipe.Compile(&device.PhysicalDevice)
		if r.construction.reversedZ {
			sp.shaderPipeline.reverseDepth()
		}
		shaderCache := device.Painter.caches.ShaderCache()
		shader := rawSD.Compile()
		sp.shader, err = shaderCache.pipelineShader(shader, r, sp.shaderPipeline)
		if err != nil {
			return err
		}
		shaderCache.CreatePending()
		if !sp.shader.RenderId.IsValid() {
			return fmt.Errorf("failed to create shader %s for subpass %d", shader.Name, index)
		}
	}
	sp.descriptorSets, sp.descriptorPool = klib.MustReturn2(
		device.createDescriptorSet(sp.shader.RenderId.descriptorSetLayout, 0))
	var err error
	for i := range c.SampledImages {
		t := &r.textures[c.SampledImages[i]].TextureId
		if !t.Sampler.IsValid() {
			t.Sampler, err = device.CreateTextureSampler(t.MipLevels, gpu_types.FilterLinear)
			if err != nil {
				return err
			}
		}
	}
	sp.sampledImages = append(sp.sampledImages, c.SampledImages...)
	sp.renderQuad = NewMeshUnitQuad(device.Painter.caches.MeshCache())
	device.Painter.caches.MeshCache().ProcessPending()
	for i := range len(sp.cmd) {
		if sp.cmd[i], err = NewCommandRecorderSecondary(device, r, index); err != nil {
			return err
		}
	}
	r.subpasses = append(r.subpasses, sp)
	return nil
}

// Use adjacent bottom-of-pipe checkpoints for the nested opaque phases.
// Only the enclosing pass and its first phase start at top of pipe.
func (r *RenderPass) nextOpaqueTiming(g *GPUDevice, cmd vk.CommandBuffer, name string) {
	if r.queries.slot != nil {
		r.opaqueTiming.end()
		r.opaqueTiming = g.beginGPUTimingAt(cmd, name, vulkan_const.PipelineStageBottomOfPipeBit)
	}
}

func (r *RenderPass) endSubpasses(g *GPUDevice, view RenderViewFrame) {
	r.finishSubpasses(g, view, nil)
}

func (r *RenderPass) finishSubpasses(g *GPUDevice, view RenderViewFrame, color *Texture) {
	cmd := r.activePrimaryCommand()
	vk.CmdEndRenderPass(cmd.buffer)
	if color != nil {
		g.TransitionImageLayout(&color.TextureId, gpu_types.ImageLayoutShaderReadOnlyOptimal,
			gpu_types.ImageAspectColorBit, gpu_types.AccessShaderReadBit, cmd)
		color.contentRevision++
	}
	r.opaqueTiming.end()
	r.opaqueTiming = gpuTimingScope{}
	r.queries = gpuDrawQueries{}
	g.geometry.depthPyramid.record(g, cmd.buffer, r, view)
	r.timing.end()
	g.copyJungleIDs(cmd.buffer)
	cmd.End()
}

func (r *RenderPass) beginNextSubpass(g *GPUDevice, extent vk.Extent2D, clearColors []vk.ClearValue, compute *geometryCompute) {
	r.beginSubpass(g, extent, clearColors, compute, uiAttachment{})
}

func (r *RenderPass) beginSubpass(g *GPUDevice, extent vk.Extent2D, clearColors []vk.ClearValue, compute *geometryCompute, attachment uiAttachment) {
	currentFrame := g.Painter.currentFrame
	r.frame = currentFrame
	viewport := vk.Viewport{
		X:        0,
		Y:        0,
		Width:    float32(extent.Width),
		Height:   float32(extent.Height),
		MinDepth: coordinates.MinDepth,
		MaxDepth: coordinates.MaxDepth,
	}
	scissor := vk.Rect2D{
		Offset: vk.Offset2D{X: 0, Y: 0},
		Extent: extent,
	}
	if r.subpassIdx == 0 {
		r.beginInfo = vk.RenderPassBeginInfo{
			SType:       vulkan_const.StructureTypeRenderPassBeginInfo,
			RenderPass:  r.Handle,
			Framebuffer: vk.Framebuffer(r.Buffer.Handle),
			RenderArea: vk.Rect2D{
				Offset: vk.Offset2D{X: 0, Y: 0},
				Extent: extent,
			},
			ClearValueCount: uint32(len(clearColors)),
		}
		if len(clearColors) > 0 {
			r.beginInfo.PClearValues = &clearColors[0]
		}
		cmd := r.activePrimaryCommand()
		cmd.Begin()
		if attachment.color != nil {
			r.beginInfo.Framebuffer = vk.Framebuffer(attachment.buffer.Handle)
			g.TransitionImageLayout(&attachment.color.TextureId, gpu_types.ImageLayoutColorAttachmentOptimal,
				gpu_types.ImageAspectColorBit, gpu_types.AccessColorAttachmentReadBit|gpu_types.AccessColorAttachmentWriteBit, cmd)
		}
		if len(g.vfx.jobs) > 0 {
			g.vfx.record(g, cmd.buffer)
		}
		if attachment.color != nil {
			r.timing = g.beginGPUTiming(cmd.buffer, "ui_target")
		} else {
			r.timing = g.static.casters.begin(g, r, cmd.buffer)
		}
		if name := r.construction.Name; name == "opaque" || r.IsShadowPass() ||
			name == "transparent" || name == "vfx_additive" || name == distortionPass || name == reducedPass {
			r.queries = g.beginDrawStatistics(cmd.buffer)
			if r.queries.slot != nil {
				if index, ok := shadowCascadeIndex(r.construction.Name); ok {
					r.queries.cascade = uint8(index + 1)
				}
			}
		}
		if r.queries.slot != nil && r.construction.Name == "opaque" {
			r.opaqueTiming = g.beginGPUTiming(cmd.buffer, "opaque-prepare")
		}
		if compute != nil {
			g.static.record(cmd.buffer, r.construction.Name, g.passes.shadowCoverage.w > 0)
			if r.construction.Name == "opaque" {
				r.nextOpaqueTiming(g, cmd.buffer, "opaque-virtual")
			}
			compute.record(cmd.buffer, currentFrame)
		}
		if r.construction.Name == "opaque" {
			r.nextOpaqueTiming(g, cmd.buffer, "opaque-early")
		}
		if u := g.passes.shadowUpdate; u.w > 0 && r.IsShadowPass() {
			// Keep projection and viewport at cascade resolution. The render
			// area limits the load-op clear, the scissor limits raster writes.
			if !g.passes.shadowRing && (u.dx != 0 || u.dy != 0) {
				g.shadowScroll.record(cmd.buffer, vk.Image(r.textures[0].Image.Handle), u.dx, u.dy)
			}
			patch := g.passes.shadowPatches.patches[0]
			viewport.X, viewport.Y = float32(patch.vx), float32(patch.vy)
			scissor = patch.area.rect()
			r.beginInfo.RenderArea = scissor
		} else if cover := g.passes.shadowCoverage; cover.w > 0 && r.IsShadowPass() {
			// Clear the whole attachment, but rasterize only where this view
			// can receive shadows. Virtual selectors still see the full map.
			scissor = cover.rect()
		}
		// Keep the full render area for the bilateral resolve. Only the
		// first subpass rasterizes the low-resolution weighted particles.
		if r.construction.Name == reducedPass {
			scissor.Extent = r.reduction.extent(extent)
			viewport.Width = float32(scissor.Extent.Width)
			viewport.Height = float32(scissor.Extent.Height)
		}
		if b := g.passes.base; b != nil && r.IsShadowPass() {
			// A retained split has just one subpass. Record both sides of
			// its transfer inline with identical viewport and scissor state.
			if b.reuse {
				// Outside the receiver scissor the shared attachment can still
				// belong to a different view. Neither load nor store it here.
				r.beginInfo.RenderArea = scissor
				b.transfer(r, cmd.buffer)
			}
			b.viewport, b.scissor = viewport, scissor
			b.beginInline(r, cmd.buffer)
		} else {
			vk.CmdBeginRenderPass(cmd.buffer, &r.beginInfo, vulkan_const.SubpassContentsSecondaryCommandBuffers)
			r.activeSecondaryCommand().Begin(viewport, scissor)
		}
		r.beginInfo.PClearValues = nil
	} else {
		spCmd := r.activeSubpassCommand(r.subpassIdx - 1)
		vk.CmdNextSubpass(r.activePrimaryCommand().buffer, vulkan_const.SubpassContentsSecondaryCommandBuffers)
		spCmd.Begin(viewport, scissor)
	}
	r.currentIdx = r.subpassIdx
	r.subpassIdx++
	if r.subpassIdx > len(r.subpasses) {
		r.subpassIdx = 0
	}
}

func (r *RenderPass) useViewCommandSet(device *GPUDevice, frame int) error {
	idx := r.viewCmdCount[frame]
	if idx >= len(r.viewCmds[frame]) {
		set, err := r.createViewCommandSet(device)
		if err != nil {
			return err
		}
		r.viewCmds[frame] = append(r.viewCmds[frame], set)
	} else {
		r.viewCmds[frame][idx].reset()
	}
	r.viewCmdCount[frame]++
	r.activeCmds = &r.viewCmds[frame][idx]
	return nil
}

func (r *RenderPass) useDefaultCommandSet() {
	r.activeCmds = nil
}

func (r *RenderPass) resetViewCommandSets(frame int) {
	if frame >= 0 && frame < len(r.viewCmdCount) {
		r.viewCmdCount[frame] = 0
	}
}

func (r *RenderPass) createViewCommandSet(device *GPUDevice) (RenderPassCommandSet, error) {
	var set RenderPassCommandSet
	var err error
	if set.cmd, err = NewCommandRecorder(device); err != nil {
		return set, err
	}
	if set.cmdSecondary, err = NewCommandRecorderSecondary(device, r, 0); err != nil {
		set.cmd.Destroy(device)
		return RenderPassCommandSet{}, err
	}
	set.subpassCmds = make([]CommandRecorderSecondary, len(r.subpasses))
	set.subpassDescriptorSets = make([][maxFramesInFlight]gpu_types.DescriptorSet, len(r.subpasses))
	set.subpassDescriptorPools = make([]gpu_types.DescriptorPool, len(r.subpasses))
	for i := range r.subpasses {
		if set.subpassCmds[i], err = NewCommandRecorderSecondary(device, r, i+1); err != nil {
			set.destroy(device)
			return RenderPassCommandSet{}, err
		}
		set.subpassDescriptorSets[i], set.subpassDescriptorPools[i], err =
			device.createDescriptorSet(r.subpasses[i].shader.RenderId.descriptorSetLayout, 0)
		if err != nil {
			set.destroy(device)
			return RenderPassCommandSet{}, err
		}
	}
	return set, nil
}

func (r *RenderPass) activeSubpassDescriptorSet(index, frame int) gpu_types.DescriptorSet {
	if r.activeCmds != nil {
		return r.activeCmds.subpassDescriptorSets[index][frame]
	}
	return r.subpasses[index].descriptorSets[frame]
}

func (r *RenderPass) activePrimaryCommand() *CommandRecorder {
	if r.activeCmds != nil {
		return &r.activeCmds.cmd
	}
	return &r.cmd[r.frame]
}

func (r *RenderPass) activeSecondaryCommand() *CommandRecorderSecondary {
	if r.activeCmds != nil {
		return &r.activeCmds.cmdSecondary
	}
	return &r.cmdSecondary[r.frame]
}

func (r *RenderPass) activeSubpassCommand(index int) *CommandRecorderSecondary {
	if r.activeCmds != nil {
		return &r.activeCmds.subpassCmds[index]
	}
	return &r.subpasses[index].cmd[r.frame]
}

func (s *RenderPassCommandSet) reset() {
	s.cmd.Reset()
	s.cmdSecondary.Reset()
	for i := range s.subpassCmds {
		s.subpassCmds[i].Reset()
	}
}

func (s *RenderPassCommandSet) destroy(device *GPUDevice) {
	if s.cmd.buffer != vk.NullCommandBuffer {
		s.cmd.Destroy(device)
	}
	if s.cmdSecondary.buffer != vk.NullCommandBuffer {
		s.cmdSecondary.Destroy(device)
	}
	for i := range s.subpassCmds {
		if s.subpassCmds[i].buffer != vk.NullCommandBuffer {
			s.subpassCmds[i].Destroy(device)
		}
	}
	for i := range s.subpassDescriptorSets {
		pool := gpu_types.DescriptorPool{}
		if i < len(s.subpassDescriptorPools) {
			pool = s.subpassDescriptorPools[i]
		}
		if pool.IsValid() ||
			len(validDescriptorSets(s.subpassDescriptorSets[i])) > 0 {
			device.LogicalDevice.bufferTrash.Add(bufferTrash{
				delay: maxFramesInFlight,
				pool:  pool,
				sets:  s.subpassDescriptorSets[i],
			})
		}
	}
	s.subpassCmds = nil
	s.subpassDescriptorSets = nil
	s.subpassDescriptorPools = nil
}

func isDepthFormat(format vulkan_const.Format) bool {
	switch format {
	case vulkan_const.FormatD16Unorm, vulkan_const.FormatD32Sfloat, vulkan_const.FormatD16UnormS8Uint,
		vulkan_const.FormatD24UnormS8Uint, vulkan_const.FormatD32SfloatS8Uint:
		return true
	}
	return false
}

func (img *RenderPassAttachmentImageCompiled) samplerInfo(deviceMax float32) vk.SamplerCreateInfo {
	info := textureSamplerInfo(img.MipLevels, img.Filter, deviceMax, 0)
	// The composite reads scene and UI color at pixel centers. Anisotropic
	// taps can cross an edge even at 1:1. Keep linear filtering for offsets.
	if img.MipLevels != 1 || img.Filter != gpu_types.FilterLinear {
		return info
	}
	switch img.Name {
	case "opaque.color", "ui_opaque.color", "ui_css.color":
		info.AnisotropyEnable = vulkan_const.False
	}
	return info
}

func NewRenderPass(device *GPUDevice, setup *RenderPassDataCompiled) (*RenderPass, error) {
	p := &RenderPass{
		construction: *setup,
		textures:     make([]Texture, 0, len(setup.AttachmentDescriptions)),
	}
	p.construction.ImageClears = append([]RenderPassAttachmentImageClear(nil), setup.ImageClears...)
	if device != nil && p.usesSwapChainClearColor() {
		if color, ok := device.LogicalDevice.SwapChain.ClearColorOverride(); ok {
			p.setClearColor(color)
		}
	}
	for i := range len(setup.AttachmentDescriptions) {
		a := &setup.AttachmentDescriptions[i]
		img := &a.Image
		if a.Image.IsInvalid() {
			continue
		}
		k := img.Name
		if k == "" {
			k = fmt.Sprintf("renderPass-%s-%d", setup.Name, i)
		}
		p.textures = append(p.textures, Texture{Key: k})
	}
	if err := p.Recontstruct(device); err != nil {
		p.Destroy(device)
		return p, err
	}
	return p, nil
}

func (p *RenderPass) Recontstruct(device *GPUDevice) error {
	p.Destroy(device)
	r := &p.construction
	var err error
	for i := range len(p.cmd) {
		if p.cmd[i], err = NewCommandRecorder(device); err != nil {
			return err
		}
	}
	for i := range len(p.cmdSecondary) {
		if p.cmdSecondary[i], err = NewCommandRecorderSecondary(device, p, 0); err != nil {
			return err
		}
	}
	// A pass may borrow every attachment, including its first color target.
	// Use the same extent as the render area even when it owns no textures.
	sc := &device.LogicalDevice.SwapChain
	extent := sc.renderExtent()
	w := extent.Width()
	h := extent.Height()
	if r.Width > 0 {
		w = int32(r.Width)
	}
	if r.Height > 0 {
		h = int32(r.Height)
	}
	{
		for i := range len(r.AttachmentDescriptions) {
			a := &r.AttachmentDescriptions[i]
			img := &a.Image
			if a.Image.IsInvalid() {
				continue
			}
			if p.IsShadowPass() && img.Usage&shadowTransferUsage == shadowTransferUsage {
				// Older devices can still draw complete cascades when the depth
				// format lacks either direction of optimal-image transfers.
				const required = gpu_types.FormatFeatureTransferSrcBit | gpu_types.FormatFeatureTransferDstBit
				if device.PhysicalDevice.FormatProperties(a.Format).OptimalTilingFeatures&required != required {
					img.Usage &^= shadowTransferUsage
				}
			}
			p.textures[i].Width = int(w)
			p.textures[i].Height = int(h)
			err := device.CreateImage(&p.textures[i].TextureId, img.MemoryProperty,
				GPUImageCreateRequest{
					ImageType:   gpu_types.ImageType2d,
					Extent:      matrix.Vec3i{int32(w), int32(h), 1},
					MipLevels:   img.MipLevels,
					ArrayLayers: img.LayerCount,
					Format:      a.Format,
					Tiling:      img.Tiling,
					Usage:       img.Usage,
					Samples:     a.Samples,
				})
			if err != nil {
				slog.Error("failed to create image for render pass attachment", "attachmentIndex", i)
				return err
			}
			err = device.LogicalDevice.CreateImageView(&p.textures[i].TextureId, img.Aspect, gpu_types.ImageViewType2d)
			if err != nil {
				const e = "failed to create image view for render pass attachment"
				for j := range i + 1 {
					device.LogicalDevice.FreeTexture(&p.textures[j].TextureId)
				}
				slog.Error(e, "attachmentIndex", i)
				return errors.New(e)
			}
			info := img.samplerInfo(device.PhysicalDevice.Properties.Limits.MaxSamplerAnisotropy)
			p.textures[i].Sampler, err = device.createSampler(info)
			if err != nil {
				for j := range i + 1 {
					device.LogicalDevice.FreeTexture(&p.textures[j].TextureId)
				}
				slog.Error("failed to create image sampler for render pass attachment", "attachmentIndex", i)
				return err
			}
			if a.InitialLayout != 0 {
				device.TransitionImageLayout(&p.textures[i].TextureId,
					a.InitialLayout, img.Aspect, img.Access, nil)
			}
		}
	}
	attachments := make([]vk.AttachmentDescription, len(r.AttachmentDescriptions))
	for i := range r.AttachmentDescriptions {
		// TODO:  Flags
		attachments[i].Flags = 0
		attachments[i].Format = r.AttachmentDescriptions[i].Format.ToVulkan()
		attachments[i].Samples = vulkan_const.SampleCountFlagBits(r.AttachmentDescriptions[i].Samples.ToVulkan())
		attachments[i].LoadOp = r.AttachmentDescriptions[i].LoadOp.ToVulkan()
		attachments[i].StoreOp = r.AttachmentDescriptions[i].StoreOp.ToVulkan()
		attachments[i].StencilLoadOp = r.AttachmentDescriptions[i].StencilLoadOp.ToVulkan()
		attachments[i].StencilStoreOp = r.AttachmentDescriptions[i].StencilStoreOp.ToVulkan()
		attachments[i].InitialLayout = r.AttachmentDescriptions[i].InitialLayout.ToVulkan()
		attachments[i].FinalLayout = r.AttachmentDescriptions[i].FinalLayout.ToVulkan()
	}
	color := make([][]vk.AttachmentReference, len(r.SubpassDescriptions))
	input := make([][]vk.AttachmentReference, len(r.SubpassDescriptions))
	preserve := make([][]uint32, len(r.SubpassDescriptions))
	depthStencil := make([][]vk.AttachmentReference, len(r.SubpassDescriptions))
	resolve := make([][]vk.AttachmentReference, len(r.SubpassDescriptions))
	for i := range r.SubpassDescriptions {
		sd := &r.SubpassDescriptions[i]
		car := sd.ColorAttachmentReferences
		iar := sd.InputAttachmentReferences
		pa := sd.PreserveAttachments
		dsa := sd.DepthStencilAttachment
		ra := sd.ResolveAttachments
		color[i] = make([]vk.AttachmentReference, len(car))
		input[i] = make([]vk.AttachmentReference, len(iar))
		preserve[i] = make([]uint32, len(pa))
		depthStencil[i] = make([]vk.AttachmentReference, len(dsa))
		resolve[i] = make([]vk.AttachmentReference, len(ra))
		for j := range car {
			color[i][j].Attachment = car[j].Attachment
			color[i][j].Layout = car[j].Layout.ToVulkan()
		}
		for j := range iar {
			input[i][j].Attachment = iar[j].Attachment
			input[i][j].Layout = iar[j].Layout.ToVulkan()
		}
		copy(preserve[i], pa)
		for j := range dsa {
			depthStencil[i][j].Attachment = dsa[j].Attachment
			depthStencil[i][j].Layout = dsa[j].Layout.ToVulkan()
		}
		for j := range ra {
			resolve[i][j].Attachment = ra[j].Attachment
			resolve[i][j].Layout = ra[j].Layout.ToVulkan()
		}
	}
	subpasses := make([]vk.SubpassDescription, len(r.SubpassDescriptions))
	for i := range r.SubpassDescriptions {
		// TODO:  Fill in the flags
		subpasses[i].Flags = 0
		subpasses[i].PipelineBindPoint = r.SubpassDescriptions[i].PipelineBindPoint.ToVulkan()
		subpasses[i].ColorAttachmentCount = uint32(len(color[i]))
		subpasses[i].InputAttachmentCount = uint32(len(input[i]))
		subpasses[i].PreserveAttachmentCount = uint32(len(preserve[i]))
		if len(color[i]) > 0 {
			subpasses[i].PColorAttachments = &color[i][0]
		}
		if len(input[i]) > 0 {
			subpasses[i].PInputAttachments = &input[i][0]
		}
		if len(preserve[i]) > 0 {
			subpasses[i].PPreserveAttachments = &preserve[i][0]
		}
		if len(depthStencil[i]) > 0 {
			subpasses[i].PDepthStencilAttachment = &depthStencil[i][0]
		}
		if len(resolve[i]) > 0 {
			subpasses[i].PResolveAttachments = &resolve[i][0]
		}
	}
	selfDependencies := make([]vk.SubpassDependency, len(r.SubpassDependencies))
	for i := range r.SubpassDependencies {
		selfDependencies[i].SrcSubpass = r.SubpassDependencies[i].SrcSubpass
		selfDependencies[i].DstSubpass = r.SubpassDependencies[i].DstSubpass
		selfDependencies[i].SrcStageMask = r.SubpassDependencies[i].SrcStageMask.ToVulkan()
		selfDependencies[i].DstStageMask = r.SubpassDependencies[i].DstStageMask.ToVulkan()
		selfDependencies[i].SrcAccessMask = r.SubpassDependencies[i].SrcAccessMask.ToVulkan()
		selfDependencies[i].DstAccessMask = r.SubpassDependencies[i].DstAccessMask.ToVulkan()
		selfDependencies[i].DependencyFlags = r.SubpassDependencies[i].DependencyFlags.ToVulkan()
	}
	info := vk.RenderPassCreateInfo{}
	info.SType = vulkan_const.StructureTypeRenderPassCreateInfo
	info.AttachmentCount = uint32(len(attachments))
	info.PAttachments = &attachments[0]
	info.SubpassCount = uint32(len(subpasses))
	info.PSubpasses = &subpasses[0]
	info.DependencyCount = uint32(len(selfDependencies))
	if len(selfDependencies) > 0 {
		info.PDependencies = &selfDependencies[0]
	}
	var handle vk.RenderPass
	if vk.CreateRenderPass(vk.Device(device.LogicalDevice.Handle), &info, nil, &handle) != vulkan_const.Success {
		return errors.New("failed to create the render pass")
	}
	p.Handle = handle
	device.LogicalDevice.dbg.track(uint64(p.Handle))
	if _, ok := shadowCascadeIndex(r.Name); ok && p.supportsLocalAtlas() {
		// Resume a directional split from its retained rigid depth. The
		// first split also serves the persistent local shadow atlas.
		attachments[0].LoadOp = vulkan_const.AttachmentLoadOpLoad
		var atlas vk.RenderPass
		if vk.CreateRenderPass(vk.Device(device.LogicalDevice.Handle), &info, nil, &atlas) == vulkan_const.Success {
			p.atlasLoad = atlas
			device.LogicalDevice.dbg.track(uint64(atlas))
		} else {
			slog.Warn("Could not create shadow load pass", "pass", r.Name)
		}
	} else if r.Name == "light_offscreen" {
		slog.Warn("Local shadows require a persistent, single-sample D16 or D32 depth pass")
	}
	if (r.currentDepth || r.rootDepth) && r.canContinueOpaque() {
		// Load ops do not affect render pass compatibility. Reuse the
		// framebuffer and all pipelines, including project overrides.
		for i := range attachments {
			attachments[i].LoadOp = vulkan_const.AttachmentLoadOpLoad
		}
		var continuation vk.RenderPass
		if vk.CreateRenderPass(vk.Device(device.LogicalDevice.Handle), &info, nil, &continuation) == vulkan_const.Success {
			p.continuation = continuation
			device.LogicalDevice.dbg.track(uint64(continuation))
		} else {
			slog.Warn("Could not create opaque continuation, disabling current-frame depth culling")
		}
	}
	for i := range r.Subpass {
		if err := p.setupSubpass(&r.Subpass[i], device, i+1); err != nil {
			return err
		}
	}
	imageViews := make([]gpu_types.ImageView, 0, len(attachments))
	missingExistingImage := false
	for i := range len(r.AttachmentDescriptions) {
		a := &r.AttachmentDescriptions[i]
		if a.Image.IsInvalid() {
			if a.Image.ExistingImage != "" {
				found := false
				for _, v := range device.LogicalDevice.renderPassCache {
					if t, ok := v.findTextureByName(a.Image.ExistingImage); ok {
						imageViews = append(imageViews, t.View)
						found = true
						break
					}
				}
				if !found {
					missingExistingImage = true
				}
			}
		} else {
			imageViews = append(imageViews, p.textures[i].View)
		}
	}
	if len(imageViews) == len(attachments) {
		p.Buffer, err = device.CreateFrameBuffer(p, imageViews, w, h)
		if err != nil {
			slog.Error("failed to create the frame buffer for the render pass", "error", err)
			return err
		}
		p.setDrawInputs(imageViews)
		if r.Name == "transparent" || r.Name == "studio-probe" {
			p.setSceneInputs(device.LogicalDevice.renderPassCache["opaque"])
		}
		if r.Name == reducedPass {
			opaque := device.LogicalDevice.renderPassCache["opaque"]
			if !opaque.SupportsVFXReduction() || len(p.drawInputs) != 1 {
				return errors.New("reduced VFX requires sampleable opaque depth")
			}
			depth, ok := opaque.findTextureByName("opaque.depth")
			if !ok || !depth.Sampler.IsValid() {
				return errors.New("missing sampler for reduced VFX depth")
			}
			p.drawInputs[0].Sampler = vk.Sampler(depth.Sampler.Handle)
		}
	} else if r.Name != swapChainRenderPassName {
		if missingExistingImage {
			return nil
		}
		return fmt.Errorf("render pass %q framebuffer has %d image views for %d attachments", r.Name, len(imageViews), len(attachments))
	}
	return nil
}

// Keep the exact views attached to this framebuffer. Imported views such
// as opaque.depth are borrowed. Unused references retain their input index.
func (p *RenderPass) setDrawInputs(views []gpu_types.ImageView) {
	refs := p.construction.SubpassDescriptions[0].InputAttachmentReferences
	p.drawInputs = make([]vk.DescriptorImageInfo, len(refs))
	for i, ref := range refs {
		if ref.Attachment < uint32(len(views)) {
			p.drawInputs[i] = vk.DescriptorImageInfo{
				ImageView:   vk.ImageView(views[ref.Attachment].Handle),
				ImageLayout: ref.Layout.ToVulkan(),
			}
		}
	}
}

func (p *RenderPass) Destroy(device *GPUDevice) {
	if p.Handle == vk.NullRenderPass {
		return
	}
	if p.atlasLoad != vk.NullRenderPass {
		vk.DestroyRenderPass(vk.Device(device.LogicalDevice.Handle), p.atlasLoad, nil)
		device.LogicalDevice.dbg.remove(uint64(p.atlasLoad))
		p.atlasLoad = vk.NullRenderPass
	}
	if p.continuation != vk.NullRenderPass {
		vk.DestroyRenderPass(vk.Device(device.LogicalDevice.Handle), p.continuation, nil)
		device.LogicalDevice.dbg.remove(uint64(p.continuation))
		p.continuation = vk.NullRenderPass
	}
	vk.DestroyRenderPass(vk.Device(device.LogicalDevice.Handle), p.Handle, nil)
	device.LogicalDevice.dbg.remove(uint64(p.Handle))
	p.Handle = vk.NullRenderPass
	device.DestroyFrameBuffer(p.Buffer)
	device.LogicalDevice.dbg.remove(p.Buffer.Handle)
	p.Buffer.Reset()
	p.drawInputs = nil
	clear(p.sceneInputs[:])
	for i := range p.textures {
		device.LogicalDevice.FreeTexture(&p.textures[i].TextureId)
		p.textures[i].TextureId = TextureId{}
	}
	for i := range p.subpasses {
		sp := &p.subpasses[i]
		// setupSubpass allocates a descriptor set + pool for every render-pass
		// (re)construction. Without freeing them here, each swap-chain remake
		// (which reconstructs every render pass) leaks one descriptor set per
		// subpass â€” the combine/composite subpass in particular â€” growing the
		// descriptor pool's backing argument buffer until a draw binds past its
		// end and the Metal driver faults (the climbing spvDescriptorSet0 offset).
		if sp.descriptorPool.IsValid() || len(validDescriptorSets(sp.descriptorSets)) > 0 {
			device.LogicalDevice.bufferTrash.Add(bufferTrash{
				delay: maxFramesInFlight,
				pool:  sp.descriptorPool,
				sets:  sp.descriptorSets,
			})
		}
		sp.descriptorPool = gpu_types.DescriptorPool{}
		sp.descriptorSets = [maxFramesInFlight]gpu_types.DescriptorSet{}
		for j := range len(sp.cmd) {
			sp.cmd[j].Destroy(device)
		}
	}
	for frame := range p.viewCmds {
		for i := range p.viewCmds[frame] {
			p.viewCmds[frame][i].destroy(device)
		}
		p.viewCmds[frame] = nil
		p.viewCmdCount[frame] = 0
	}
	p.activeCmds = nil
	p.subpasses = klib.WipeSlice(p.subpasses)
	for i := range p.cmd {
		p.cmd[i].Destroy(device)
	}
	for i := range p.cmdSecondary {
		p.cmdSecondary[i].Destroy(device)
	}
}
