// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"sync"
	"sync/atomic"

	"kaijuengine.com/rendering/gpu_types"
)

// Raw copies name only a Vulkan image. Keep one invalidation flag per
// donor-capable allocation, without retaining textures or their CPU tiles.
// A queued subrect update clones rayImage and shares the same flag.
type surfaceImages struct {
	mu       sync.Mutex
	writes   map[gpu_types.Image]*atomic.Bool
	revision atomic.Uint64
}

func (s *surfaceImages) watch(image gpu_types.Image) *atomic.Bool {
	if !image.IsValid() {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if flag := s.writes[image]; flag != nil {
		return flag
	}
	if s.writes == nil {
		s.writes = make(map[gpu_types.Image]*atomic.Bool)
	}
	flag := new(atomic.Bool)
	s.writes[image] = flag
	return flag
}

func (s *surfaceImages) invalidate(image gpu_types.Image) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if flag := s.writes[image]; flag != nil && !flag.Swap(true) {
		s.revision.Add(1)
	}
}

// Forget before vkDestroyImage can return this handle to the allocator.
// Captured snapshots keep the old flag until their last use.
func (s *surfaceImages) forget(image gpu_types.Image) {
	s.mu.Lock()
	delete(s.writes, image)
	s.mu.Unlock()
}

func (scene *surfaceSnapshotGI) staleDonor() bool {
	if scene != nil {
		for _, o := range scene.objects {
			for _, tile := range [...]*rayImage{o.material.base, o.material.orm, o.material.emission} {
				if tile != nil && tile.rawWrite != nil && tile.rawWrite.Load() {
					return true
				}
			}
		}
	}
	return false
}
