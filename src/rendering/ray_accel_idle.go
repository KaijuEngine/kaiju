package rendering

import vk "kaijuengine.com/rendering/vulkan"

// The slot fence covers both the prior build and all its consumers. A large
// TLAS and its build buffers can tie up the driver together even when freed
// off-thread. Retire the build buffers on the first empty visit in that case.
// Keep the TLAS itself (and all small bundles) for one more slot visit.
// build clears previous on an empty visit, so a returning view must pass
// through prepareTop before it can read the input or scratch again.
func (f *rayFrame) retireIdleTop(device vk.Device, q *rayRetirement) {
	if f.top.backing.allocated == 0 {
		return
	}
	if len(f.previous) != 0 {
		if f.top.backing.allocated >= rayCompactBudget {
			q.buffer(device, &f.input)
			q.buffer(device, &f.scratch)
		}
		return
	}
	q.structure(device, &f.top)
	q.buffer(device, &f.input)
	q.buffer(device, &f.scratch)
}
