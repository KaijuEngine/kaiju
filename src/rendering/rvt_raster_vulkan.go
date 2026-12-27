// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"errors"
	"image"
	"slices"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/terrainvt"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// Only input words are mapped. Raster and compression output remain on the
// device and are copied directly into mip zero of the physical atlas.
const (
	rvtGeometry = iota
	rvtPixels
	rvtPrograms
	rvtBlocks
	rvtBlockLayout
	rvtBuffers
)

const (
	rvtFrameBudget = 128 << 20
	rvtIdleBudget  = 32 << 20
)

type rvtRasterGPU struct {
	shaders       [2]*Shader
	pending, idle []*rvtDispatch
	frames        [maxFramesInFlight][]*rvtDispatch
}

type rvtDispatch struct {
	cmd     CommandRecorder
	sets    [2][maxFramesInFlight]gpu_types.DescriptorSet
	pools   [2]gpu_types.DescriptorPool
	groups  [2][3]uint32
	blocks  [rvtBuffers]*geometryBlock
	atlas   *Texture
	image   gpu_types.Image
	regions []vk.BufferImageCopy
}

func (g *GPUDevice) SupportsRVTWriter() bool {
	if g == nil || g.LogicalDevice.backend != nil || !g.LogicalDevice.IsValid() || g.Painter.caches == nil || !g.PhysicalDevice.FindGraphicsFamiliy().IsCompute {
		return false
	}
	l := &g.PhysicalDevice.Properties.Limits
	return l.MaxPerStageDescriptorStorageBuffers >= 3 && l.MaxDescriptorSetStorageBuffers >= 3 &&
		l.MaxComputeWorkGroupSize[0] >= 8 && l.MaxComputeWorkGroupSize[1] >= 8 && l.MaxComputeWorkGroupInvocations >= 64 &&
		l.MaxStorageBufferRange > 0
}

// RenderRVTPages is called on the render thread. Prepare every split before
// publishing any of them: a failed batch falls back atomically to CPU pages.
// Commands join the frame's upload pass and retire on its ordinary fence.
func (g *GPUDevice) RenderRVTPages(pages []terrainvt.RenderPage, atlas *Texture) error {
	if len(pages) == 0 {
		return nil
	}
	if !g.SupportsRVTWriter() {
		return errors.New("RVT compute writer unavailable")
	}
	if atlas == nil || !atlas.TextureId.IsValid() || atlas.MipLevels != 1 ||
		atlas.Format != atlasGPUFormat(atlas.PhysicalFormat()) {
		return errors.New("RVT requires a resident single-mip physical atlas")
	}
	k := &g.rvtRaster
	var jobs []*rvtDispatch
	remaining := rvtFrameBudget - rvtDispatchBytes(k.pending)
	var prepare func([]terrainvt.RenderPage) error
	prepare = func(part []terrainvt.RenderPage) error {
		b, err := packRVTPages(part, g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange)
		if errors.Is(err, errRVTBatchSize) && len(part) > 1 {
			mid := len(part) / 2
			if err := prepare(part[:mid]); err != nil {
				return err
			}
			return prepare(part[mid:])
		}
		if err != nil {
			return err
		}
		if len(k.pending)+len(jobs) >= 64 || (len(b.input)+b.outputWords+len(b.writers))*4 > remaining {
			return errRVTBatchSize
		}
		job := new(rvtDispatch)
		if n := len(k.idle); n > 0 {
			job = k.idle[n-1]
			k.idle = slices.Delete(k.idle, n-1, n)
		}
		jobs = append(jobs, job)
		if err := job.prepare(g, part, atlas, b); err != nil {
			return err
		}
		remaining -= job.bytes()
		if remaining < 0 {
			return errRVTBatchSize
		}
		return nil
	}
	if err := prepare(pages); err != nil {
		for _, job := range jobs {
			job.destroy(g)
		}
		return err
	}
	g.imageWriteMu.Lock()
	k.pending = append(k.pending, jobs...)
	g.imageWriteMu.Unlock()
	return nil
}

// DiscardRVTPages detaches a retiring physical image on the render thread.
// Submitted resources remain alive until their frame slot is reclaimed.
func (g *GPUDevice) DiscardRVTPages(atlas *Texture) {
	if g == nil || atlas == nil {
		return
	}
	g.imageWriteMu.Lock()
	defer g.imageWriteMu.Unlock()
	g.pendingImageWrites = slices.DeleteFunc(g.pendingImageWrites, func(w pendingImageWrite) bool { return w.texture == atlas })
	g.rvtRaster.pending = slices.DeleteFunc(g.rvtRaster.pending, func(j *rvtDispatch) bool {
		if j.atlas != atlas {
			return false
		}
		j.destroy(g)
		return true
	})
}

// CPU fallback/baked tiles can reclaim a queued GPU slot before a frame is
// acquired. CPU uploads run first, so omit copies superseded in the meantime.
// Virtual atlas writes always cover whole physical tiles, including borders.
// Called with imageWriteMu held; no Vulkan operation runs on the producer.
func (k *rvtRasterGPU) supersede(atlas *Texture, writes []stagedImageWrite) {
	for _, j := range k.pending {
		if j.atlas != atlas {
			continue
		}
		j.regions = slices.DeleteFunc(j.regions, func(region vk.BufferImageCopy) bool {
			dst := rvtRegion(region)
			for _, w := range writes {
				r := w.Region
				if dst.In(image.Rect(int(r.X()), int(r.Y()), int(r.X()+r.Width()), int(r.Y()+r.Height()))) {
					return true
				}
			}
			return false
		})
	}
}

func rvtRegion(region vk.BufferImageCopy) image.Rectangle {
	x, y := int(region.ImageOffset.X), int(region.ImageOffset.Y)
	return image.Rect(x, y, x+int(region.ImageExtent.Width), y+int(region.ImageExtent.Height))
}

func (j *rvtDispatch) prepare(g *GPUDevice, pages []terrainvt.RenderPage, atlas *Texture, b *rvtRasterBatch) error {
	j.atlas, j.image = atlas, atlas.Image
	j.groups = [2][3]uint32{b.groups}
	var metadata []uint32
	var output int
	if compressedAtlas(atlas.atlasFormat) {
		var err error
		metadata, output, j.groups[1], err = packRVTCompression(pages, atlas.atlasFormat)
		if err != nil {
			return err
		}
	}
	if err := j.destinations(pages, b, metadata); err != nil {
		return err
	}
	if j.cmd.buffer == vk.NullCommandBuffer {
		var err error
		j.cmd, err = NewCommandRecorder(g)
		if err != nil {
			return err
		}
		if j.cmd.fence == vk.NullFence {
			return errors.New("RVT command allocation failed")
		}
	}
	words := [rvtBuffers]int{len(b.input), b.outputWords, len(b.writers), output, len(metadata)}
	for i, n := range words {
		if n == 0 {
			continue
		}
		size := 4 * n
		if uint64(size) > uint64(g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange) {
			return errRVTBatchSize
		}
		if block := j.blocks[i]; block == nil || block.capacity < size {
			if block != nil {
				block.destroy(g)
			}
			if i == rvtPixels || i == rvtBlocks {
				j.blocks[i] = allocateGeometryBlock(g, size, gpu_types.BufferUsageStorageBufferBit|gpu_types.BufferUsageTransferSrcBit, gpu_types.MemoryPropertyDeviceLocalBit)
			} else {
				j.blocks[i] = newGeometryBlock(g, size, gpu_types.BufferUsageStorageBufferBit)
			}
			if j.blocks[i] == nil {
				return errors.New("RVT compute storage allocation failed")
			}
		}
	}
	for i, src := range [rvtBuffers][]uint32{rvtGeometry: b.input, rvtPrograms: b.writers, rvtBlockLayout: metadata} {
		if len(src) > 0 {
			copy(j.blocks[i].mapped, unsafe.Slice((*byte)(unsafe.Pointer(&src[0])), len(src)*4))
		}
	}
	var descriptors descriptorBatch
	for pass, bindings := range [2][3]int{{rvtGeometry, rvtPixels, rvtPrograms}, {rvtPixels, rvtBlocks, rvtBlockLayout}} {
		if j.groups[pass][2] == 0 {
			break
		}
		for i, n := range j.groups[pass] {
			if n == 0 || n > g.PhysicalDevice.Properties.Limits.MaxComputeWorkGroupCount[i] {
				return errRVTBatchSize
			}
		}
		shader := g.rvtRaster.shaders[pass]
		if shader == nil {
			shader = newBuiltinComputeShader([2]string{rvtRasterShader, rvtCompressShader}[pass])
			if err := g.CreateShader(shader, g.Painter.caches.AssetDatabase()); err != nil {
				if shader.RenderId.compModule.IsValid() {
					g.releaseShaderHandle(shader.RenderId)
				}
				return err
			}
			g.rvtRaster.shaders[pass] = shader
		}
		if !j.pools[pass].IsValid() {
			var err error
			j.sets[pass], j.pools[pass], err = g.createDescriptorSet(shader.RenderId.descriptorSetLayout, 0)
			if err != nil {
				return err
			}
		}
		set := vk.DescriptorSet(j.sets[pass][0].Handle)
		for binding, i := range bindings {
			descriptors.addBuffer(set, uint32(binding), vc.DescriptorTypeStorageBuffer, bufferInfo(vk.Buffer(j.blocks[i].buffer.Handle), vk.DeviceSize(words[i]*4)))
		}
	}
	descriptors.submit(vk.Device(g.LogicalDevice.Handle))
	return nil
}

func (j *rvtDispatch) destinations(pages []terrainvt.RenderPage, b *rvtRasterBatch, metadata []uint32) error {
	j.regions = j.regions[:0]
	for i, p := range pages {
		header := b.input[i*rvtPageWords:][:rvtPageWords]
		x, y := p.AtlasOffset.X, p.AtlasOffset.Y
		w, h := int(header[3]), int(header[7])
		layers := int(header[8])
		if x < 0 || y < 0 || x > j.atlas.Width-w || y > j.atlas.Height-h ||
			layers > 1 && (p.LayerHeight < h || p.LayerHeight > (j.atlas.Height-y-h)/(layers-1)) {
			return errors.New("RVT tile outside physical atlas")
		}
		for layer := range layers {
			dst := image.Rect(x, y, x+w, y+h)
			for _, previous := range j.regions {
				if dst.Overlaps(rvtRegion(previous)) {
					return errors.New("overlapping RVT physical slots")
				}
			}
			offset := int(header[9]) + layer*w*h
			if len(metadata) > 0 {
				if (x|y|w|h)&3 != 0 {
					return errors.New("unaligned RVT compressed copy")
				}
				offset = int(metadata[len(j.regions)*4+1])
			}
			j.regions = append(j.regions, vk.BufferImageCopy{
				BufferOffset:     vk.DeviceSize(offset * 4),
				ImageSubresource: vk.ImageSubresourceLayers{AspectMask: vk.ImageAspectFlags(vc.ImageAspectColorBit), LayerCount: 1},
				ImageOffset:      vk.Offset3D{X: int32(x), Y: int32(y)},
				ImageExtent:      vk.Extent3D{Width: uint32(w), Height: uint32(h), Depth: 1},
			})
			y += p.LayerHeight
		}
	}
	return nil
}

func (j *rvtDispatch) record(g *GPUDevice) {
	j.cmd.Begin()
	cmd := j.cmd.buffer
	output := rvtPixels
	for pass, groups := range j.groups {
		if groups[2] == 0 {
			break
		}
		if pass == 1 {
			rvtBarrier(cmd, vc.PipelineStageComputeShaderBit, vc.AccessShaderReadBit)
			output = rvtBlocks
		}
		id := &g.rvtRaster.shaders[pass].RenderId
		set := vk.DescriptorSet(j.sets[pass][0].Handle)
		vk.CmdBindPipeline(cmd, vc.PipelineBindPointCompute, vk.Pipeline(id.computePipeline.Handle))
		vk.CmdBindDescriptorSets(cmd, vc.PipelineBindPointCompute, vk.PipelineLayout(id.pipelineLayout.Handle), 0, 1, &set, 0, nil)
		vk.CmdDispatch(cmd, groups[0], groups[1], groups[2])
	}
	rvtBarrier(cmd, vc.PipelineStageTransferBit, vc.AccessTransferReadBit)
	id := &j.atlas.TextureId
	g.TransitionImageLayout(id, gpu_types.ImageLayoutTransferDstOptimal, gpu_types.ImageAspectColorBit, gpu_types.AccessTransferWriteBit, &j.cmd)
	vk.CmdCopyBufferToImage(cmd, vk.Buffer(j.blocks[output].buffer.Handle), vk.Image(id.Image.Handle),
		vc.ImageLayoutTransferDstOptimal, uint32(len(j.regions)), &j.regions[0])
	g.TransitionImageLayout(id, gpu_types.ImageLayoutShaderReadOnlyOptimal, gpu_types.ImageAspectColorBit, gpu_types.AccessShaderReadBit, &j.cmd)
	j.atlas.contentRevision++
	j.cmd.End()
	g.Painter.forceQueueCommand(j.cmd, true)
}

func rvtBarrier(cmd vk.CommandBuffer, dst vc.PipelineStageFlagBits, access vc.AccessFlagBits) {
	barrier := vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vc.AccessShaderWriteBit), DstAccessMask: vk.AccessFlags(access)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit), vk.PipelineStageFlags(dst), 0, 1, &barrier, 0, nil, 0, nil)
}

func (k *rvtRasterGPU) enqueue(g *GPUDevice, frame int) {
	g.imageWriteMu.Lock()
	defer g.imageWriteMu.Unlock()
	for _, job := range k.pending {
		if len(job.regions) > 0 && job.atlas.Image == job.image && job.image.IsValid() {
			job.record(g)
			k.frames[frame] = append(k.frames[frame], job)
		} else {
			job.destroy(g)
		}
	}
	clear(k.pending)
	k.pending = k.pending[:0]
}

func (k *rvtRasterGPU) retire(g *GPUDevice, frame int) {
	idleBytes := rvtDispatchBytes(k.idle)
	for _, job := range k.frames[frame] {
		job.atlas = nil
		n := job.bytes()
		if len(k.idle) < 4 && idleBytes+n <= rvtIdleBudget {
			k.idle = append(k.idle, job)
			idleBytes += n
		} else {
			job.destroy(g)
		}
	}
	clear(k.frames[frame])
	k.frames[frame] = k.frames[frame][:0]
}

func (j *rvtDispatch) bytes() int {
	n := 0
	for _, block := range j.blocks {
		if block != nil {
			n += block.capacity
		}
	}
	return n
}

func rvtDispatchBytes(jobs []*rvtDispatch) int {
	n := 0
	for _, job := range jobs {
		n += job.bytes()
	}
	return n
}

func (j *rvtDispatch) destroy(g *GPUDevice) {
	if j.cmd.buffer != vk.NullCommandBuffer {
		j.cmd.Destroy(g)
	}
	for pass, pool := range j.pools {
		if pool.IsValid() {
			gpuBufferTrashReleaser{device: g}.FreeDescriptorSets(pool, validDescriptorSets(j.sets[pass]))
		}
	}
	for _, b := range j.blocks {
		if b != nil {
			b.destroy(g)
		}
	}
}

func (k *rvtRasterGPU) destroy(g *GPUDevice) {
	for _, group := range append(k.frames[:], k.pending, k.idle) {
		for _, j := range group {
			j.destroy(g)
		}
	}
	for _, s := range k.shaders {
		if s != nil {
			g.releaseShaderHandle(s.RenderId)
		}
	}
	*k = rvtRasterGPU{}
}
