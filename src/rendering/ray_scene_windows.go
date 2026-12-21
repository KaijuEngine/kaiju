//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"slices"
	"unsafe"

	"kaijuengine.com/rendering/internal/d3d12"
	vk "kaijuengine.com/rendering/vulkan"
)

// DXR and Vulkan consume identical 64-byte instance descriptors, including
// the high-byte mask and triangle-cull-disable flag. InstanceID is the alpha
// mask offset. InstanceIndex selects the separate material table.
type directRayInstance = vk.AccelerationStructureInstanceKHR

// The native buffer wrapper changes on topology replacement and does not
// own the source Mesh or its hierarchy. Each mutable pose has a private
// BLAS in each flight slot, eligible for in-place refit after its fence.
type directRayKey struct {
	mesh     *d3d12.Mesh
	pose     *rayPose
	revision uint64
	slot     uint8
	masked   bool
}

func directRayMeshKey(item *rayInstance, slot int) directRayKey {
	m := item.mesh
	key := directRayKey{mesh: m.MeshId.native.(*directMesh).Mesh, pose: item.pose, masked: item.mask != 0}
	if m.dynamic || item.pose != nil {
		key.slot = uint8(slot + 1)
	}
	if !m.dynamic {
		key.revision = m.rayRevision()
	}
	return key
}

type directBottom struct {
	as                     d3d12.Acceleration
	key                    directRayKey
	revision, poseRevision uint64
	idleSince              uint64
	slots                  uint8
}

type directRaySlot struct {
	top                  d3d12.Acceleration
	previous             []directRayInstance
	compacting, retiring uint64
}

type directRayScene struct {
	cache         map[directRayKey]*directBottom
	warm          []*directBottom
	frame         uint64
	slots         [2]directRaySlot
	instances     []directRayInstance
	palette       []gpuMat4
	masks         d3d12.RayBuffer
	masksResident bool
	hits          directRayHits
}

func (s *directRayScene) skin(p *rayPose) []byte {
	if p == nil {
		return nil
	}
	n := len(p.world)
	if n == 0 {
		return []byte{}
	}
	s.palette = slices.Grow(s.palette[:0], n)[:n]
	packMatrices(s.palette, p.world)
	return unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(s.palette))), n*64)
}

func (s *directRayScene) bottom(b *direct3D, item *rayInstance, slot int, stats *RayTracingStats) (uintptr, error) {
	key := directRayMeshKey(item, slot)
	entry := s.cache[key]
	if entry == nil {
		entry = &directBottom{key: key}
		s.cache[key] = entry
	} else if entry.idleSince != 0 {
		entry.idleSince = 0
		stats.WarmHits++
	}
	if entry.slots&(1<<slot) != 0 {
		return entry.as.Address(), nil
	}
	entry.slots |= 1 << slot
	stats.BLASCount++
	built := entry.as.Address() != 0
	if !built || entry.revision != item.mesh.rayRevision() || key.pose != nil && key.pose.revision != entry.poseRevision {
		if err := b.BuildBLAS(&entry.as, key.mesh, key.masked, key.slot != 0, s.skin(key.pose)); err != nil {
			return 0, err
		}
		if built {
			stats.BLASRefits++
		} else {
			stats.BLASBuilds++
		}
		entry.revision = item.mesh.rayRevision()
		if key.pose != nil {
			entry.poseRevision = key.pose.revision
		}
	}
	return entry.as.Address(), nil
}

func (s *directRayScene) collect(b *direct3D, instances []rayInstance, slot int, stats *RayTracingStats) error {
	s.instances = s.instances[:0]
	var last *rayInstance
	var address uintptr
	for i := range instances {
		item := &instances[i]
		if item.mesh == nil {
			continue
		}
		if item.mask > 0xffffff {
			return errors.New("DXR alpha offset exceeds 24 bits")
		}
		if last == nil || item.mesh != last.mesh || item.pose != last.pose || (item.mask == 0) != (last.mask == 0) {
			id := &item.mesh.MeshId
			if !id.rayTriangles() {
				continue
			}
			if mesh, ok := id.native.(*directMesh); !ok || mesh == nil || mesh.Mesh == nil {
				return errors.New("DXR scene has no native mesh")
			}
			var err error
			if address, err = s.bottom(b, item, slot, stats); err != nil {
				return err
			}
			last = item
		}
		if item.mesh.dynamic || item.pose != nil {
			stats.AnimatedInstances++
		}
		p := rayPlacement(item.model, uint64(address))
		p.InstanceCustomIndexAndMask |= item.mask
		s.instances = append(s.instances, p)
	}
	stats.Instances = len(s.instances)
	return nil
}

// Only immutable structures with no outstanding references enter the warm
// list. Keep it ordered by retirement so byte pressure evicts oldest first.
func (s *directRayScene) retire(slot int, limit uint64, stats *RayTracingStats) {
	f := &s.slots[slot]
	for key, entry := range s.cache {
		if entry.slots != 0 {
			stats.AccelerationBytes += entry.as.Bytes()
		} else if entry.idleSince == 0 {
			if key.slot != 0 || entry.as.Bytes() > limit {
				f.retiring += entry.as.Bytes()
				entry.as.Close()
				delete(s.cache, key)
				continue
			}
			entry.idleSince = s.frame
			s.warm = append(s.warm, entry)
		}
	}
	keep := s.warm[:0]
	for _, entry := range s.warm {
		if entry.idleSince != 0 {
			keep = append(keep, entry)
			stats.WarmBytes += entry.as.Bytes()
		}
	}
	clear(s.warm[len(keep):])
	s.warm = keep
	for len(keep) > 0 && (stats.WarmBytes > limit || len(keep) > 512 || s.frame-keep[0].idleSince >= rayWarmLifetime) {
		entry := keep[0]
		stats.WarmBytes -= entry.as.Bytes()
		f.retiring += entry.as.Bytes()
		entry.as.Close()
		delete(s.cache, entry.key)
		keep = keep[1:]
	}
	s.warm = slices.Delete(s.warm, 0, len(s.warm)-len(keep))
}

// Bound optional copies independently of the GPU build workload. Leave
// addresses referenced by active TLASes untouched.
func (s *directRayScene) compact(b *direct3D, slot int, stats *RayTracingStats) {
	if stats.BLASBuilds+stats.BLASRefits != 0 {
		return
	}
	tried := 0
	f := &s.slots[slot]
	for _, entry := range s.warm {
		if tried >= rayCompactCopies || f.compacting >= rayCompactBudget {
			break
		}
		size := entry.as.Bytes()
		if !entry.as.PendingCompaction() || size > rayCompactBudget-f.compacting {
			continue
		}
		tried++
		if copied, _ := b.CompactBLAS(&entry.as); copied {
			f.compacting += size
			stats.WarmBytes -= size - entry.as.Bytes()
			stats.BLASCompactions++
		}
	}
}

func (s *directRayScene) build(b *direct3D, r *rayRenderer, stats *RayTracingStats) (d3d12.RayScene, error) {
	var scene d3d12.RayScene
	slot := b.FrameSlot()
	f := &s.slots[slot]
	f.compacting, f.retiring = 0, 0
	s.frame++
	if s.cache == nil {
		s.cache = make(map[directRayKey]*directBottom)
	}
	for _, entry := range s.cache {
		entry.slots &^= 1 << slot
	}
	if err := s.collect(b, r.instances, slot, stats); err != nil {
		return scene, err
	}
	s.retire(slot, min(b.VideoMemory()/48, 256<<20), stats)
	s.compact(b, slot, stats)
	if len(s.instances) == 0 {
		f.previous = f.previous[:0]
		f.retiring += f.top.Bytes()
		f.top.Close()
		if s.slots[1-slot].top.Address() == 0 {
			f.retiring += b.ScratchBytes()
			b.FreeRayScratch()
		}
	} else if stats.BLASBuilds+stats.BLASRefits != 0 || !slices.Equal(s.instances, f.previous) {
		data := unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(s.instances))), len(s.instances)*64)
		if err := b.BuildTLAS(&f.top, data); err != nil {
			return scene, err
		}
		f.previous = append(f.previous[:0], s.instances...)
		stats.TLASBuilds++
	}

	for i := range s.slots {
		stats.AccelerationBytes += s.slots[i].top.Bytes()
		stats.CompactionBytes += s.slots[i].compacting
		stats.RetirementBytes += s.slots[i].retiring
	}
	stats.AccelerationBytes += b.ScratchBytes() + stats.WarmBytes + stats.CompactionBytes + stats.RetirementBytes
	if !r.settings.indirect() && s.hits.meshes != nil {
		s.hits.close()
	}
	if !r.settings.Foliage {
		s.masks.Close()
		s.masksResident = false
	}
	if len(s.instances) == 0 {
		return scene, nil
	}
	m := &r.masks
	if r.settings.Foliage && m.count != 0 {
		first := len(m.words)
		if m.dirty[0] || !s.masksResident {
			first = 0
		}
		var err error
		if scene.Masks, err = s.masks.Upload(b.Device, m.words, first); err != nil {
			return scene, err
		}
		m.dirty[0] = false
		s.masksResident = true
		stats.MaskedInstances, stats.MaskBytes = m.count, uint64(len(m.words))*4
	}
	scene.TLAS = &f.top
	if r.settings.indirect() {
		if err := s.hits.upload(b, r, &scene, stats); err != nil {
			s.hits.close()
			return scene, err
		}
	}
	return scene, nil
}

func (s *directRayScene) idle(b *direct3D) {
	if s.cache != nil {
		s.destroy(b)
	}
}

func (s *directRayScene) destroy(b *direct3D) {
	for _, entry := range s.cache {
		entry.as.Close()
	}
	for i := range s.slots {
		s.slots[i].top.Close()
	}
	s.hits.close()
	s.masks.Close()
	b.FreeRayScratch()
	*s = directRayScene{}
}
