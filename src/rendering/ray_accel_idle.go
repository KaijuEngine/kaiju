package rendering

import vk "kaijuengine.com/rendering/vulkan"

// The caller has waited for this slot's fence and found no instances. The
// first empty visit clears previous on return from build. Give brief gaps that
// one visit of grace, then release just this slot's TLAS and build buffers.
// Retain the CPU slice capacity so the next populated view can repack in place.
func (f *rayFrame) retireIdleTop(device vk.Device, q *rayRetirement) {
	if len(f.previous) != 0 || f.top.backing.allocated == 0 {
		return
	}
	q.structure(device, &f.top)
	q.buffer(device, &f.input)
	q.buffer(device, &f.scratch)
}
