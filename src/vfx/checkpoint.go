package vfx

import (
	"slices"
	"unsafe"
)

// Checkpoint is transient editor seek data, owned by one lease. Device memory
// is never read back. A new GPU generation replays the bounded birth history.
type Checkpoint struct {
	owner   Player
	elapsed float64
	stopped bool
	streams []stream
	pose    *playbackPose
	inputs  []parameterInput
}

func reserved[T any](data []T) int64 {
	var item T
	return int64(cap(data)) * int64(unsafe.Sizeof(item))
}

// CheckpointBytes estimates the full reserved payload before opting in.
// Strip quads are derived on demand and aren't duplicated.
func (h Player) CheckpointBytes() int64 {
	if !h.Valid() || h.slot.query != nil || h.slot.inputsDirty {
		return 0
	}
	s := h.slot
	size := int64(unsafe.Sizeof(Checkpoint{})) + reserved(s.streams) + reserved(s.inputs)
	if s.pose != nil {
		for _, binding := range s.pose.bindings {
			if binding != nil {
				return 0
			}
		}
		size += int64(unsafe.Sizeof(*s.pose)) + reserved(s.pose.anchors)
	}
	for i := range s.streams {
		t := &s.streams[i]
		size += reserved(t.life) + reserved(t.sprites)
		if x := t.events; x != nil {
			size += int64(unsafe.Sizeof(*x)) + reserved(x.trace) + reserved(x.travel) + reserved(x.pending)
		}
		if x := t.gpu; x != nil {
			size += int64(unsafe.Sizeof(*x)) + reserved(x.history) + reserved(x.survivors)
		}
		if x := t.spatial; x != nil {
			size += int64(unsafe.Sizeof(*x)) + reserved(x.world)
		}
		if x := t.strip; x != nil {
			size += int64(unsafe.Sizeof(*x)) + reserved(x.frames) + reserved(x.free) + reserved(x.history)
		}
	}
	return size
}

func copyBuffer[T any](dst, src []T) []T {
	if cap(dst) < cap(src) {
		dst = make([]T, 0, cap(src))
	}
	dst = dst[:len(src)]
	copy(dst, src)
	return dst
}

// Copy into the destination's own backing arrays. Restore must leave addresses
// published to the renderer and the simulation workers intact.
func copyStream(dst, src *stream, restore bool) {
	next := *src
	next.life = copyBuffer(dst.life, src.life)
	next.sprites = copyBuffer(dst.sprites, src.sprites)
	if x := src.gpu; x != nil {
		if dst.gpu == nil {
			dst.gpu = new(GPUStream)
		}
		g := *x
		if restore {
			g.Generation = dst.gpu.Generation + 1
		}
		g.history = copyBuffer(dst.gpu.history, x.history)
		g.survivors = copyBuffer(dst.gpu.survivors, x.survivors)
		*dst.gpu = g
		next.gpu = dst.gpu
	}
	if x := src.spatial; x != nil {
		if dst.spatial == nil {
			dst.spatial = new(spatialState)
		}
		a := *x
		a.world = copyBuffer(dst.spatial.world, x.world)
		*dst.spatial = a
		next.spatial = dst.spatial
	}
	if x := src.strip; x != nil {
		if dst.strip == nil {
			dst.strip = new(stripState)
		}
		a := *x
		a.quads = dst.strip.quads[:0]
		a.history = copyBuffer(dst.strip.history, x.history)
		a.frames = copyBuffer(dst.strip.frames, x.frames)
		a.free = copyBuffer(dst.strip.free, x.free)
		*dst.strip = a
		next.strip = dst.strip
	}
	if x := src.events; x != nil {
		if dst.events == nil {
			dst.events = new(eventState)
		}
		a := *x
		a.trace = copyBuffer(dst.events.trace, x.trace)
		a.travel = copyBuffer(dst.events.travel, x.travel)
		a.pending = copyBuffer(dst.events.pending, x.pending)
		*dst.events = a
		next.events = dst.events
	}
	*dst = next
}

// CaptureCheckpoint reuses storage after its first capture. The caller owns
// invalidation when changing wind, targets, triggers or the preview path.
func (h Player) CaptureCheckpoint(c *Checkpoint) bool {
	if c == nil || h.CheckpointBytes() == 0 {
		return false
	}
	s := h.slot
	if c.owner != h {
		*c = Checkpoint{owner: h, streams: make([]stream, len(s.streams))}
	}
	c.elapsed, c.stopped = s.elapsed, s.stopEvents
	c.inputs = copyBuffer(c.inputs, s.inputs)
	if s.pose != nil {
		if c.pose == nil {
			c.pose = new(playbackPose)
		}
		c.pose.source = s.pose.source
		c.pose.anchors = copyBuffer(c.pose.anchors, s.pose.anchors)
	}
	for i := range s.streams {
		copyStream(&c.streams[i], &s.streams[i], false)
	}
	return true
}

func (h Player) RestoreCheckpoint(c *Checkpoint) bool {
	if c == nil || !h.Valid() || c.owner != h || h.CheckpointBytes() == 0 || !slices.Equal(h.slot.inputs, c.inputs) {
		return false
	}
	s := h.slot
	s.elapsed, s.stopEvents = c.elapsed, c.stopped
	if c.pose != nil {
		s.pose.source = c.pose.source
		copy(s.pose.anchors, c.pose.anchors)
	}
	for i := range s.streams {
		copyStream(&s.streams[i], &c.streams[i], true)
	}
	return true
}
