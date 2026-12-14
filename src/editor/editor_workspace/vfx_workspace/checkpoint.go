package vfx_workspace

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// Only the artist's working preview opts in. One-shot renders, background
// thumbnails and comparisons must not evict the artist's checkpoints.
type seekPlayer interface {
	CheckpointBytes() int64
	CaptureCheckpoint(*vfx.Checkpoint) bool
	RestoreCheckpoint(*vfx.Checkpoint) bool
}
type seekCache struct {
	frames []int
	data   []vfx.Checkpoint
	origin matrix.Vec3
	stride int
}

func (t *transport) remember(origin matrix.Vec3) {
	if !t.cacheEnabled || t.liveEdit || t.frame <= 0 || t.sourcePose != nil {
		return
	}
	p, ok := t.preview.(seekPlayer)
	if !ok {
		return
	}
	c := &t.cache
	if c.stride == 0 {
		size := p.CheckpointBytes()
		if size <= 0 {
			return
		}
		n := min(16, int((24<<20)/size))
		if n < 1 {
			c.stride = -1
			return
		}
		c.stride = max(30, (t.lastFrame()+n-1)/n)
		c.origin = origin
		c.frames = make([]int, n)
		c.data = make([]vfx.Checkpoint, n)
	}
	if c.stride < 0 || t.frame%c.stride != 0 {
		return
	}
	index := t.frame/c.stride - 1
	if index < len(c.frames) && c.frames[index] == 0 && p.CaptureCheckpoint(&c.data[index]) {
		c.frames[index] = t.frame
	}
}
func (t *transport) resume(origin matrix.Vec3) {
	c := &t.cache
	if c.origin != origin {
		*c = seekCache{}
	}
	if t.target < t.frame || t.target-t.frame > 1 {
		best := -1
		for i, f := range c.frames {
			if f > 0 && f <= t.target && (t.target < t.frame || f > t.frame) && (best < 0 || f > c.frames[best]) {
				best = i
			}
		}
		if best >= 0 && t.preview.(seekPlayer).RestoreCheckpoint(&c.data[best]) {
			t.frame = c.frames[best]
			return
		}
	}
	if t.target < t.frame {
		t.preview.Restart()
		t.frame = -1
	}
}
