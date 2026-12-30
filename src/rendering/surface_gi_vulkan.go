package rendering

import (
	"errors"

	vk "kaijuengine.com/rendering/vulkan"
)

// Compute traversal needs no acceleration structure handles or device
// addresses. The mesh prefix stays resident when only placements change.
type softwareRayScene struct {
	reuse surfaceReuse
	tree  softwareRayTree
	slots [maxFramesInFlight]struct {
		data                   *geometryBlock
		revision, meshRevision uint64
	}
}

func softwareGISettings(s RayTracingSettings) RayTracingSettings {
	if !s.GlobalIllumination {
		return RayTracingSettings{}
	}
	// Let the raster passes continue to handle direct shadows, AO and
	// reflections. Only replace diffuse lighting on compute-only devices.
	s.Reflections, s.ContactShadows, s.AmbientOcclusion = false, false, false
	s.DirectionalShadows, s.LocalShadows = false, false
	return s
}

func (s *softwareRayScene) upload(g *GPUDevice, slot int, instances []rayInstance) error {
	stats := &g.rays.accel.stats
	*stats = rayAccelStats{}
	for i := range instances {
		if m := instances[i].mesh; m != nil && m.MeshId.rayTriangles() {
			stats.Instances++
		}
	}
	if stats.Instances == 0 {
		// Drop references to retired mesh snapshots immediately. Other slots
		// may still be in flight, so keep the generation counters monotonic
		// and retire each GPU allocation only after its own fence wait.
		s.tree = softwareRayTree{revision: s.tree.revision, meshRevision: s.tree.meshRevision}
		if b := s.slots[slot].data; b != nil {
			b.destroy(g)
			s.slots[slot].data = nil
		}
		stats.Bytes = s.residentBytes()
		return nil
	}
	s.tree.maxBytes = uint64(g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange)
	words, err := s.tree.build(instances)
	if err != nil {
		return err
	}
	if len(words) <= 1 || uint64(len(words))*4 > s.tree.maxBytes {
		return errors.New("invalid software GI tree or storage range exceeded")
	}
	stats.BLASCount = len(s.tree.meshes)
	f := &s.slots[slot]
	if f.data == nil || f.revision != s.tree.revision {
		start := 0
		if f.data != nil && f.meshRevision == s.tree.meshRevision {
			start = s.tree.sceneOffset
		}
		if !uploadRayWords(g, &f.data, words, start) {
			return errors.New("allocating software GI scene")
		}
		f.revision, f.meshRevision = s.tree.revision, s.tree.meshRevision
		stats.TLASBuilds++
	}
	stats.Bytes = s.residentBytes()
	return nil
}

func (s *softwareRayScene) residentBytes() uint64 {
	var size uint64
	for i := range s.slots {
		if b := s.slots[i].data; b != nil {
			size += uint64(b.capacity)
		}
	}
	return size
}

func (s *softwareRayScene) descriptor(slot int) vk.DescriptorBufferInfo {
	b := s.slots[slot].data
	return bufferInfo(vk.Buffer(b.buffer.Handle), vk.DeviceSize(b.capacity))
}

func (s *softwareRayScene) destroy(g *GPUDevice) {
	for i := range s.slots {
		if b := s.slots[i].data; b != nil {
			b.destroy(g)
		}
	}
	*s = softwareRayScene{}
}
