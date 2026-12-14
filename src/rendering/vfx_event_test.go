package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/vfx"
)

// Compare secondary sprites with the actual GPU parent frames. The child
// dispatch runs only after the source has expired and its history wrapped.
func TestVFXEventReadback(t *testing.T) {
	stock, secondary := vfxComputeModule(t), vfxModule(t, "vfx_event")
	draw := func(spv []byte, g *vfx.GPUStream) []vfx.Sprite {
		t.Helper()
		input := packVFX(make([]uint32, vfxInputWords(g)), g, nil)
		out := make([]uint32, vfxSpriteOffset/4+g.Live*16+1)
		out[0], out[len(out)-1] = 6, 0xfeedface
		if err := offscreen.RunBindings(spv, [][]uint32{input, out, make([]uint32, vfxStateStride/4)}, vfxDispatchGroups(g.Live), 1); err != nil {
			t.Fatal(err)
		}
		if out[1] != uint32(g.Live) || out[len(out)-1] != 0xfeedface {
			t.Fatalf("drew %d, expected %d and guard intact", out[1], g.Live)
		}
		return unsafe.Slice((*vfx.Sprite)(unsafe.Pointer(&out[vfxSpriteOffset/4])), g.Live)
	}
	for _, on := range []string{"birth", "death"} {
		t.Run(on, func(t *testing.T) {
			a := vfx.Appearance{Shape: "glow", Color: []string{"#ffffff"}, Size: []matrix.Float{1}}
			src := vfx.Layer{Name: "source", Capacity: 71, Appearance: a,
				Emission: vfx.Emission{Shape: "ball", Bursts: []vfx.Burst{{Count: 71}}},
				Lifetime: matrix.Vec2{2.75 * vfx.Tick, 2.75 * vfx.Tick},
				Radius:   3, Offset: matrix.Vec3{3, 2, 1}, Velocity: matrix.Vec3{6, 7, 8},
				Spread: matrix.Vec3{4, 8, 5}, Acceleration: matrix.Vec3{0, -12, 9}}
			dst := vfx.Layer{Name: "child", Capacity: 142, Appearance: a,
				Events:   []vfx.Event{{On: on, Count: 2, Source: src.Name, InheritVelocity: .5}},
				Lifetime: matrix.Vec2{1, 1}, Offset: matrix.Vec3{1, -4, 2},
				Velocity: matrix.Vec3{7, 2, 4}, Acceleration: matrix.Vec3{4, -10, 0}}
			p, err := vfx.Compile(vfx.NewEffect(on, src, dst))
			if err != nil {
				t.Fatal(err)
			}
			h, _ := p.NewGPUPool(1, 1).AcquireSeeded(345)
			parent, child := h.GPUStream(0), h.GPUStream(1)
			if parent == nil || child == nil || !child.Plan.Event {
				t.Fatal("missing GPU event pair")
			}
			parent.NextSerial = 1<<58 - 34
			child.NextSerial = 1<<32 - 7
			h.Step(vfx.Tick, matrix.Vec3{1, 4, 3})
			if on == "death" {
				h.Step(2*vfx.Tick, matrix.Vec3{5, 6, 7})
			}
			frames := draw(stock, parent)
			if on == "death" {
				h.Step(vfx.Tick, matrix.Vec3{9, 8, 7})
			}
			for range 7 {
				h.Step(vfx.Tick, matrix.Vec3{})
			}
			if parent.Live != 0 || child.Live != 142 {
				t.Fatal("wrong event populations")
			}
			got := draw(secondary, child)
			const dt = 7 * vfx.Tick
			dv := dst.Acceleration.Scale(dt)
			for _, f := range frames {
				v := dst.Velocity.Add(f.Velocity.Scale(.5))
				pos := f.Position.Add(dst.Offset).Add(v.Add(dv.Scale(.5)).Scale(dt))
				count := 0
				for _, b := range got {
					if b.Position.Subtract(pos).Length() < .0001 && b.Velocity.Subtract(v.Add(dv)).Length() < .0001 {
						count++
					}
				}
				if count != 2 {
					t.Fatalf("expected two children at %v with velocity %v, got %d", pos, v.Add(dv), count)
				}
			}
		})
	}
}
