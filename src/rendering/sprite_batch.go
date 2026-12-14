package rendering

import (
	"unsafe"

	"kaijuengine.com/vfx"
)

// SpriteBatch is one lifetime and one stream per layer. Only the live prefix
// is copied into each view's capture. Keep the backing array for its lifetime.
type SpriteBatch struct {
	ShaderDataBase
	Sprites []vfx.Sprite
}

func (*SpriteBatch) Size() int { return int(unsafe.Sizeof(vfx.Sprite{})) }

// Bypass general per-instance transforms, visibility journals and comparisons.
// The render thread only consumes the snapshot, never the simulation buffer.
func (d *DrawInstanceGroup) captureSprites(state *DrawInstanceViewState) {
	f := &state.frameData
	size := d.instanceSize
	if cap(f.raw) < d.spriteCapacity*size {
		f.raw = make([]byte, 0, d.spriteCapacity*size)
	}
	f.raw = f.raw[:0]
	count := 0
	capacity := 0
	for _, instance := range d.Instances {
		b := instance.(*SpriteBatch)
		if b.IsDestroyed() {
			d.untrackInstance(b.Base())
			continue
		}
		d.Instances[count] = b
		count++
		capacity += cap(b.Sprites)
		if !b.IsInView() || len(b.Sprites) == 0 {
			continue
		}
		src := unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(b.Sprites))), len(b.Sprites)*size)
		f.raw = append(f.raw, src...)
	}
	clear(d.Instances[count:])
	d.Instances = d.Instances[:count]
	d.spriteCapacity = capacity
	f.visibleCount = len(f.raw) / size
	state.visibleCount = f.visibleCount
	d.visibleCount = f.visibleCount
	f.revision++
	f.ready = true
	state.upload.invalidate()
}
