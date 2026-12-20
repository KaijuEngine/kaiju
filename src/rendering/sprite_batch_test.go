package rendering

import (
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func testSprite(x, y, z matrix.Float) vfx.Sprite {
	return vfx.Sprite{Position: matrix.Vec3{x, y, z}, Width: 1, Height: 1, Color: matrix.ColorWhite()}
}

func TestSpriteCaptureLayout(t *testing.T) {
	s := vfx.Sprite{
		Position: matrix.Vec3{1, 2, 3}, Phase: 4,
		Color: matrix.Color{5, 6, 7, 8},
		Width: 9, Height: 10, Age: 11, Shape: 12,
		Velocity: matrix.Vec3{13, 14, 15}, Spin: 16,
	}
	src := []vfx.Sprite{{}, s}
	var dst [2]packedSprite
	if n := packSpriteBlock(dst[:], src, nil); n != 1 || spriteStride != 64 {
		t.Fatalf("captured %d sprites with stride %d", n, spriteStride)
	}
	for i, x := range dst[0] {
		if x != float32(i+1) {
			t.Fatalf("sprite lane %d = %g, want %d", i, x, i+1)
		}
	}
}

func TestSpriteStride(t *testing.T) {
	var device GPUPhysicalDevice
	device.Properties.Limits.MinUniformBufferOffsetAlignment = 256
	var shader Shader
	shader.DriverData.Stride = 64
	for _, name := range []string{"vfx.vert.spv", "vfx_cinematic.vert.spv", "vfx_motion.vert.spv"} {
		shader.data.Vertex = name
		if got := device.instanceVertexStride(&shader); got != 64 {
			t.Fatalf("%s sprite vertex stride %d", name, got)
		}
	}
	shader.data.Vertex = "basic.vert.spv"
	if got := device.instanceVertexStride(&shader); got != 256 {
		t.Fatalf("changed unrelated shader stride %d", got)
	}
}

func TestCinematicBatchIdentity(t *testing.T) {
	var d Drawings
	var m Material
	var motion vfxMotionFrame
	if packedSize(VFXSurface{}) != 48 || packedSize(motion.push) != 128 {
		t.Fatal("cinematic push constant ABI changed")
	}
	a, b := &SpriteBatch{Surface: &VFXSurface{}}, &SpriteBatch{Surface: &VFXSurface{}}
	g := NewDrawInstanceGroup(nil, a.Size(), nil)
	g.MaterialInstance = &m
	g.AddInstance(a)
	sd := ShaderDraw{instanceGroups: []DrawInstanceGroup{g}}
	draw := Drawing{Material: &m, ShaderData: b}
	check := func(want int) {
		t.Helper()
		if got := d.matchGroup(&sd, &draw); got != want {
			t.Fatalf("matchGroup = %d, want %d", got, want)
		}
	}
	check(0)
	b.Surface.Controls[2] = 1
	check(-1)
	b.Surface.Controls[2] = 0
	b.Motion = &m
	check(-1)
	b.Motion = nil
	b.Surface = nil
	check(-1)
}

func TestSpriteCapture(t *testing.T) {
	a := &SpriteBatch{Sprites: make([]vfx.Sprite, 2, 8)}
	b := &SpriteBatch{Sprites: make([]vfx.Sprite, 1, 4)}
	a.Sprites[0], a.Sprites[1], b.Sprites[0] = testSprite(0, 0, 0), testSprite(1, 0, 0), testSprite(2, 0, 0)
	if a.Size() != 64 {
		t.Fatal("shader requires four vec4 lanes")
	}
	group := NewDrawInstanceGroup(nil, a.Size(), nil)
	group.MaterialInstance = &Material{}
	group.AddInstance(a)
	group.AddInstance(b)
	b.Sprites[0].Width = 23
	state := group.viewStateForView(nil)
	group.captureSprites(state, nil)
	b.Sprites[0].Width = 0
	f := &state.frameData
	if len(f.raw) != 192 || f.visibleCount != 3 || cap(f.raw) != 12*64 || (*packedSprite)(unsafe.Pointer(&f.raw[128]))[8] != 23 {
		t.Fatal("corrupt snapshot")
	}
	if n := testing.AllocsPerRun(100, func() {
		a.Sprites = a.Sprites[:8]
		group.captureSprites(state, nil)
		a.Sprites = a.Sprites[:1]
		group.captureSprites(state, nil)
	}); n != 0 {
		t.Fatal(n)
	}
	b.Deactivate()
	group.captureSprites(state, nil)
	if f.visibleCount != 1 {
		t.Fatal("inactive stream visible")
	}
	a.Destroy()
	group.captureSprites(state, nil)
	if f.visibleCount != 0 || group.spriteCapacity != 4 || len(group.Instances) != 1 {
		t.Fatal("destroyed batch retained")
	}
}

func TestSpriteCaptureViews(t *testing.T) {
	a := &SpriteBatch{Sprites: []vfx.Sprite{
		testSprite(0, 0, 0), testSprite(20, 0, 0), testSprite(0, 0, 10),
		testSprite(0, 0, 0), testSprite(0, 0, 0), testSprite(0, 0, 0),
		testSprite(5.75, 0, 0), testSprite(5.05, 0, 0),
	}}
	a.Sprites[3].Color[3] = 0
	a.Sprites[4].Width = 0
	a.Sprites[5].Height = 0
	// The center is outside the orthographic view, but the rotated quad can overlap it.
	a.Sprites[6].Height = 2
	// Half a pixel outside the unjittered view. Leave room for TAA.
	a.Sprites[7].Width, a.Sprites[7].Height = .01, .01
	group := NewDrawInstanceGroup(nil, a.Size(), nil)
	group.MaterialInstance = &Material{}
	group.AddInstance(a)
	ortho := cameras.NewStandardCameraOrthographic(10, 10, 100, 100, matrix.Vec3{0, 0, 5})
	other := cameras.NewStandardCamera(100, 100, 100, 100, matrix.Vec3{20, 0, 5})
	left := newRenderViewFrame(newRenderView(RenderViewOptions{Camera: ortho}, 1))
	right := newRenderViewFrame(newRenderView(RenderViewOptions{Camera: cameras.NewSnapshotCamera(other)}, 2))
	capture := func() {
		group.CaptureDataForView(LightsForRender{}, left)
		group.CaptureDataForView(LightsForRender{}, right)
	}
	capture()
	for _, tc := range []struct {
		v    RenderViewFrame
		want []int
	}{{left, []int{0, 6, 7}}, {right, []int{1}}} {
		f := &group.viewStateForView(tc.v.Key()).frameData
		if f.visibleCount != len(tc.want) || len(f.raw) != len(tc.want)*a.Size() {
			t.Fatalf("view %d captured %d sprites", tc.v.Order, f.visibleCount)
		}
		for i, index := range tc.want {
			got := (*packedSprite)(unsafe.Pointer(&f.raw[i*a.Size()]))
			if *got != packSprite(&a.Sprites[index]) {
				t.Fatalf("sprite %d in view %d: got %+v", i, tc.v.Order, got)
			}
		}
	}
	if n := testing.AllocsPerRun(50, capture); n != 0 {
		t.Fatalf("%g allocations per view pair", n)
	}
}

func TestSpriteBlockVisibility(t *testing.T) {
	cam := cameras.NewStandardCamera(1024, 768, 1024, 768, matrix.Vec3{0, 0, 10})
	f, ok := spriteFrustum(cam)
	if !ok {
		t.Fatal("camera has no frustum")
	}
	src, dst, ref := make([]vfx.Sprite, 256), make([]vfx.Sprite, 256), make([]vfx.Sprite, 256)
	for _, kind := range []string{"visible", "invisible", "mixed", "transparent", "sparse"} {
		for i := range src {
			s := testSprite(matrix.Float(i%13)/10, matrix.Float(i%17)/10, matrix.Float(i%19)/10)
			s.Phase, s.Age = matrix.Float(i)/256, matrix.Float(i%107)/107
			s.Width, s.Height = 1+s.Age, 2-s.Phase
			switch kind {
			case "invisible":
				s.Position[2] += 200
			case "mixed":
				s.Position[0] = matrix.Float((i*11)%41) - 20
				s.Position[1] = matrix.Float((i*7)%29) - 14
			case "transparent":
				s.Color[3] = 0
			case "sparse":
				s.Color[3] = float32(i%13) / 13
				if i%5 == 0 {
					s.Width = 0
				}
				if i%7 == 0 {
					s.Height = 0
				}
			}
			src[i] = s
		}
		for _, n := range []int{1, 2, 31, 32, 33, 129, 255, 256} {
			got, want := reduceSpriteBounds(src[:n]), spriteBoundsScalar(src[:n])
			if got.lo.AsVec3() != want.lo.AsVec3() || got.hi.AsVec3() != want.hi.AsVec3() ||
				got.minAttr.AsVec3() != want.minAttr.AsVec3() || got.maxAttr.AsVec3() != want.maxAttr.AsVec3() {
				t.Fatalf("%s bounds mismatch for %d sprites: %+v vs %+v", kind, n, got, want)
			}
			expected := 0
			for i := range n {
				expected += captureSpriteBlock(ref[expected:], src[i:i+1], f.Planes[:])
			}
			count := captureSpriteBlock(dst, src[:n], f.Planes[:])
			if !slices.Equal(dst[:count], ref[:expected]) {
				t.Fatalf("%s capture mismatch for %d sprites (%d vs %d)", kind, n, count, expected)
			}
		}
	}
}

func BenchmarkSpriteCapture(b *testing.B) {
	const n = 100_000
	a := &SpriteBatch{Sprites: make([]vfx.Sprite, n)}
	group := NewDrawInstanceGroup(nil, a.Size(), nil)
	group.MaterialInstance = &Material{}
	group.AddInstance(a)
	state := group.viewStateForView(nil)
	cam := cameras.NewSnapshotCamera(cameras.NewStandardCamera(1024, 768, 1024, 768, matrix.Vec3{0, 0, 10}))
	for _, tc := range []struct {
		name    string
		outside int
	}{{"RawCopy", 0}, {"Visible", 0}, {"Outside", n}, {"Interleaved", n / 2}} {
		b.Run(tc.name, func(b *testing.B) {
			for i := range a.Sprites {
				x := matrix.Float(i%37) * .05
				if tc.outside == n || (tc.outside > 0 && i%2 == 0) {
					x += 35
				}
				a.Sprites[i] = testSprite(x, matrix.Float(i%29)*.05, 0)
			}
			group.captureSprites(state, cam)
			if state.visibleCount != n-tc.outside {
				b.Fatalf("unexpected population %d", state.visibleCount)
			}
			b.ReportAllocs()
			if tc.name == "RawCopy" {
				src := unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(a.Sprites))), n*a.Size())
				for b.Loop() {
					copy(state.frameData.raw, src)
				}
			} else {
				for b.Loop() {
					group.captureSprites(state, cam)
				}
			}
			b.ReportMetric(float64(len(state.frameData.raw)), "bytes/upload")
		})
	}
}
