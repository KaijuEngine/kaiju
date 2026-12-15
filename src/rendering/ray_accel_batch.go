package rendering

import (
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// Bound the extra working set for parallel construction. A single large
// mesh still gets the full input and scratch space it would need alone.
const (
	rayBLASBatchLimit = 32
	rayBLASBatchBytes = 8 << 20
)

type rayBLASBatch struct {
	infos    [rayBLASBatchLimit]vk.AccelerationStructureBuildGeometryInfoKHR
	geometry [rayBLASBatchLimit]vk.AccelerationStructureGeometryKHR
	ranges   [rayBLASBatchLimit]vk.AccelerationStructureBuildRangeInfoKHR
	pointers [rayBLASBatchLimit]*vk.AccelerationStructureBuildRangeInfoKHR
	input    [rayBLASBatchLimit]vk.DeviceSize
	scratch  [rayBLASBatchLimit]vk.DeviceSize
}

// Disjoint input and scratch ranges let a single vkCmdBuildAccelerationStructuresKHR
// run multiple independent BLAS builds. Vertex stride and index size are multiples
// of four. Scratch alignment applies to every build, not just the buffer base.
// Mutable geometry uses its own batch so skinning always writes at offset zero.
func (b *rayBLASBatch) layout(pending []rayBuild, alignment uint32, inputLimit, scratchLimit vk.DeviceSize) (count int, input, scratch vk.DeviceSize) {
	for i := 0; i < min(len(pending), rayBLASBatchLimit); i++ {
		p := &pending[i]
		offset := vk.DeviceSize(rayScratch(uint64(scratch), alignment))
		endInput, endScratch := input+p.inputBytes(), offset+p.blas.scratch
		if i > 0 && (p.mutable || endInput > inputLimit || endScratch > scratchLimit) {
			break
		}
		b.input[i], b.scratch[i] = input, offset
		count, input, scratch = i+1, endInput, endScratch
		if p.mutable {
			break
		}
	}
	return
}

func (f *rayFrame) prepareBottom(g *GPUDevice, pending []rayBuild, alignment uint32, singleInput, singleScratch vk.DeviceSize) error {
	input, scratch := singleInput, singleScratch
	for len(pending) != 0 {
		n, a, b := f.bottom.layout(pending, alignment, rayBLASBatchBytes, rayBLASBatchBytes)
		input, scratch = max(input, a), max(scratch, b)
		pending = pending[n:]
	}
	// Batching is optional. Retry at the original one-mesh minimum if a
	// device cannot allocate the preferred sizes. Recording uses actual caps.
	const usage = rayInput | vk.BufferUsageFlags(vc.BufferUsageTransferDstBit)
	if err := f.staging.ensure(g, input, usage, false); err != nil {
		if input == singleInput {
			return err
		}
		if err := f.staging.ensure(g, singleInput, usage, false); err != nil {
			return err
		}
	}
	pad := vk.DeviceSize(alignment) - 1
	if err := f.bottomScratch.ensure(g, scratch+pad, rayScratchUsage, false); err != nil {
		if scratch == singleScratch {
			return err
		}
		return f.bottomScratch.ensure(g, singleScratch+pad, rayScratchUsage, false)
	}
	return nil
}

func (b *rayBLASBatch) describe(i int, build *rayBuild, input, scratch vk.DeviceAddress) {
	b.infos[i] = build.info(input+uint64(b.input[i]), &b.geometry[i])
	b.infos[i].DstAccelerationStructure = build.blas.structure.handle
	b.infos[i].ScratchData.DeviceAddress = scratch + uint64(b.scratch[i])
	b.ranges[i] = vk.AccelerationStructureBuildRangeInfoKHR{PrimitiveCount: build.mesh.indexCount / 3}
	b.pointers[i] = &b.ranges[i]
}

func (f *rayFrame) recordBottom(cmd vk.CommandBuffer, s *rayAccel, alignment uint32) {
	b := &f.bottom
	scratch := rayScratch(f.bottomScratch.address, alignment)
	inputLimit := min(f.staging.size, rayBLASBatchBytes)
	scratchLimit := min(f.bottomScratch.size-vk.DeviceSize(scratch-f.bottomScratch.address), rayBLASBatchBytes)
	for pending := s.pending; len(pending) != 0; {
		n, _, _ := b.layout(pending, alignment, inputLimit, scratchLimit)
		for i := range n {
			p := &pending[i]
			f.verts = vk.BufferCopy{DstOffset: b.input[i], Size: p.vertexBytes()}
			f.indices = vk.BufferCopy{DstOffset: b.input[i] + f.verts.Size, Size: vk.DeviceSize(p.mesh.indexCount) * 4}
			vk.CmdCopyBuffer(cmd, vk.Buffer(p.mesh.vertexBuffer.Handle), f.staging.handle, 1, &f.verts)
			vk.CmdCopyBuffer(cmd, vk.Buffer(p.mesh.indexBuffer.Handle), f.staging.handle, 1, &f.indices)
			b.describe(i, p, f.staging.address, scratch)
			if p.blas.built {
				s.stats.BLASRefits++
			} else {
				s.stats.BLASBuilds++
			}
			p.blas.meshRevision, p.blas.built = p.meshRevision, true
		}
		stage, write := rayTransferStage, vk.AccessFlags(vc.AccessTransferWriteBit)
		if p := &pending[0]; p.pose != nil {
			const compute = vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit)
			f.sync(cmd, stage, compute, write, vk.AccessFlags(vc.AccessShaderReadBit|vc.AccessShaderWriteBit))
			p.skinVertices(cmd, s.skin)
			stage |= compute
			write |= vk.AccessFlags(vc.AccessShaderWriteBit)
			p.blas.poseRevision = p.pose.revision
		}
		f.sync(cmd, stage, rayBuildStage, write, vk.AccessFlags(vc.AccessShaderReadBit))
		vk.CmdBuildAccelerationStructuresKHR(cmd, uint32(n), &b.infos[0], &b.pointers[0])
		pending = pending[n:]
		if len(pending) != 0 {
			// The next batch can overwrite both shared regions after this one.
			f.sync(cmd, rayBuildStage, rayTransferStage|rayBuildStage, rayWrite|rayRead, rayRead|rayWrite)
		}
	}
}
