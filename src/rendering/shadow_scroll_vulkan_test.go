package rendering

import (
	"os"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestShadowScrollCopiesRetainedDepth(t *testing.T) {
	for _, shift := range [][2]int{{128, 0}, {-128, 0}, {0, 256}, {0, -256}, {0, lightDepthMapHeight - 1}, {1 - lightDepthMapWidth, 0}} {
		dx, dy := shift[0], shift[1]
		src, dst := shadowCopyRegion(dx, dy)
		if src.ImageSubresource.AspectMask != vk.ImageAspectFlags(vc.ImageAspectDepthBit) || src.ImageSubresource.LayerCount != 1 ||
			src.ImageExtent.Depth != 1 || src.BufferOffset != 0 || src.BufferRowLength != 0 || src.BufferImageHeight != 0 {
			t.Fatalf("invalid packed D16 copy %+v", src)
		}
		for _, axis := range [][5]int{
			{dx, int(src.ImageOffset.X), int(dst.X), int(src.ImageExtent.Width), lightDepthMapWidth},
			{dy, int(src.ImageOffset.Y), int(dst.Y), int(src.ImageExtent.Height), lightDepthMapHeight},
		} {
			d, first, last, count, size := axis[0], axis[1], axis[2], axis[3], axis[4]
			if last-first != d || min(first, last) != 0 || max(first, last)+count != size {
				t.Fatalf("incorrect overlap for shift %v, got %+v -> %+v", shift, src, dst)
			}
		}
	}
}

func TestShadowScrollPartition(t *testing.T) {
	// Every allowed page displacement must produce two disjoint regions
	// covering the whole attachment, including the largest nonempty overlap.
	for axis, side := range [2]int{lightDepthMapWidth, lightDepthMapHeight} {
		for delta := shadowPageSize - side; delta < side; delta += shadowPageSize {
			if delta == 0 {
				continue
			}
			var prev, next staticShadowKey
			prev.paged, next.paged = true, true
			next.matrix[12+axis] = 2 * matrix.Float(delta) / matrix.Float(side)
			u := shadowStrip(prev, next)
			src, dst := shadowCopyRegion(u.dx, u.dy)
			x, y := int(dst.X), int(dst.Y)
			w, h := int(src.ImageExtent.Width), int(src.ImageExtent.Height)
			if u.w*u.h+w*h != lightDepthMapWidth*lightDepthMapHeight ||
				(u.x < x+w && u.x+u.w > x && u.y < y+h && u.y+u.h > y) ||
				u.w == 0 || u.h == 0 || u.x < 0 || u.y < 0 ||
				u.x+u.w > lightDepthMapWidth || u.y+u.h > lightDepthMapHeight {
				t.Fatalf("invalid partition for axis %d shift %d: updated %+v, retained %d,%d %dx%d", axis, delta, u, x, y, w, h)
			}
		}
	}
}

func TestDiagonalShadowPartition(t *testing.T) {
	const side = lightDepthMapWidth / shadowPageSize
	for x := 1 - side; x < side; x++ {
		for y := 1 - side; y < side; y++ {
			if x == 0 || y == 0 {
				continue
			}
			var prev, next staticShadowKey
			next.matrix[12], next.matrix[13] = 2*matrix.Float(x)/side, 2*matrix.Float(y)/side
			a := shadowStrip(prev, next)
			b := a.second()
			src, dst := shadowCopyRegion(a.dx, a.dy)
			regions := [...]shadowUpdate{a, b, {x: int(dst.X), y: int(dst.Y), w: int(src.ImageExtent.Width), h: int(src.ImageExtent.Height)}}
			if a.pages()+regions[2].pages() != shadowPages {
				t.Fatalf("incorrect total for shift %d,%d: %+v", x, y, regions)
			}
			for i, r := range regions {
				if r.w <= 0 || r.h <= 0 || r.x < 0 || r.y < 0 || r.x+r.w > lightDepthMapWidth || r.y+r.h > lightDepthMapHeight {
					t.Fatalf("invalid region %+v", r)
				}
				for _, q := range regions[:i] {
					if r.x < q.x+q.w && q.x < r.x+r.w && r.y < q.y+q.h && q.y < r.y+r.h {
						t.Fatalf("overlapping rectangles %+v", regions)
					}
				}
			}
		}
	}
}

func TestShadowScrollBuiltInPassesAndFallback(t *testing.T) {
	for _, name := range []string{"light_depth", "light_depth_csm1", "light_depth_csm2"} {
		data, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/passes/" + name + ".renderpass")
		if err != nil {
			t.Fatal(err)
		}
		raw, err := NewRenderPassData(string(data))
		if err != nil {
			t.Fatal(err)
		}
		g := &GPUDevice{shadowScroll: gpuShadowScroll{tried: true, block: &geometryBlock{}}}
		p := RenderPass{construction: raw.Compile(g), textures: make([]Texture, 1)}
		p.Buffer.Handle = unsafe.Pointer(&p)
		tex := &p.textures[0].TextureId
		tex.Image.Handle = unsafe.Pointer(tex)
		tex.Width, tex.Height = lightDepthMapWidth, lightDepthMapHeight
		tex.Format, tex.Layout = gpu_types.FormatD16Unorm, gpu_types.ImageLayoutShaderReadOnlyOptimal
		if !g.ensureShadowScroll(&p) {
			t.Fatalf("%s does not support depth scrolling", name)
		}
		if n := testing.AllocsPerRun(100, func() { g.ensureShadowScroll(&p) }); n != 0 {
			t.Fatalf("warmed shadow scroll preparation allocated %g times", n)
		}
		tex.Layout = gpu_types.ImageLayoutUndefined
		if g.ensureShadowScroll(&p) {
			t.Fatal("accepted an undefined depth image")
		}
		tex.Layout = gpu_types.ImageLayoutShaderReadOnlyOptimal
		p.construction.AttachmentDescriptions[0].Image.Usage &^= gpu_types.ImageUsageTransferDstBit
		if !p.canRetainShadow() {
			t.Fatal("copy-free ring required transfer usage")
		}
		if g.ensureShadowScroll(&p) {
			t.Fatal("accepted an image missing transfer usage")
		}
	}
}
