package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/vfx"
)

func TestSpriteCapture(t *testing.T) {
	a := &SpriteBatch{Sprites: make([]vfx.Sprite, 2, 8)}
	b := &SpriteBatch{Sprites: make([]vfx.Sprite, 1, 4)}
	if a.Size() != 64 {
		t.Fatal("shader requires four vec4 lanes")
	}
	group := NewDrawInstanceGroup(nil, a.Size(), nil)
	group.MaterialInstance = &Material{}
	group.AddInstance(a)
	group.AddInstance(b)
	b.Sprites[0].Width = 23
	state := group.viewStateForView(nil)
	group.captureSprites(state)
	b.Sprites[0].Width = 0
	f := &state.frameData
	if len(f.raw) != 192 || f.visibleCount != 3 || cap(f.raw) != 12*64 || (*vfx.Sprite)(unsafe.Pointer(&f.raw[128])).Width != 23 {
		t.Fatal("corrupt snapshot")
	}
	if n := testing.AllocsPerRun(100, func() {
		a.Sprites = a.Sprites[:8]
		group.captureSprites(state)
		a.Sprites = a.Sprites[:1]
		group.captureSprites(state)
	}); n != 0 {
		t.Fatal(n)
	}
	b.Deactivate()
	group.captureSprites(state)
	if f.visibleCount != 1 {
		t.Fatal("inactive stream visible")
	}
	a.Destroy()
	group.captureSprites(state)
	if f.visibleCount != 0 || group.spriteCapacity != 4 || len(group.Instances) != 1 {
		t.Fatal("destroyed batch retained")
	}
}
