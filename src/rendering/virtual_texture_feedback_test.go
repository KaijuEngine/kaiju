package rendering

import (
	"bytes"
	"encoding/binary"
	"image"
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestVirtualTextureFeedbackLifetime(t *testing.T) {
	var g GPUDevice
	g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange = virtualFeedbackBytes
	if g.RegisterVirtualTexture() != 0 {
		t.Fatal("allocated feedback on device without fragment atomics")
	}
	g.PhysicalDevice.Features.FragmentStoresAndAtomics = true
	for i := uint16(1); i <= virtualFeedbackIDs; i++ {
		if id := g.RegisterVirtualTexture(); id != i {
			t.Fatalf("ID %d, expected %d", id, i)
		}
	}
	if g.RegisterVirtualTexture() != 0 {
		t.Fatal("overflow in packed feedback IDs")
	}
	slot := &g.virtualFeedback.slots[0]
	slot.block = &geometryBlock{mapped: make([]byte, virtualFeedbackBytes)}
	data := g.feedbackBuffer(0).mapped
	binary.LittleEndian.PutUint32(data, 1<<22|5<<18|450<<9|511)
	binary.LittleEndian.PutUint32(data[4:], 2<<22)
	binary.LittleEndian.PutUint32(data[8:], 0xffffffff)
	binary.LittleEndian.PutUint32(data[12:], 1<<22)
	g.UnregisterVirtualTexture(2)
	if g.RegisterVirtualTexture() != 2 {
		t.Fatal("unregistered ID not reclaimed")
	}
	g.collectVirtualFeedback(0)
	if got := g.VirtualTextureRequests(1); !slices.Equal(got, []VirtualTexturePage{{5, 511, 450}, {}}) {
		t.Fatalf("page decode or routing: %v", got)
	}
	if got := g.VirtualTextureRequests(virtualFeedbackIDs); !slices.Equal(got, []VirtualTexturePage{{15, 511, 511}}) {
		t.Fatalf("upper feedback bits: %v", got)
	}
	if len(g.VirtualTextureRequests(2)) != 0 || len(g.VirtualTextureRequests(1)) != 0 {
		t.Fatal("stale request survived a stream replacement or drain")
	}
	if slot.used || !bytes.Equal(data, make([]byte, len(data))) {
		t.Fatal("retired slot contains live requests")
	}
	binary.LittleEndian.PutUint32(g.feedbackBuffer(0).mapped, 2<<22)
	g.collectVirtualFeedback(0)
	if got := g.VirtualTextureRequests(2); !slices.Equal(got, []VirtualTexturePage{{}}) {
		t.Fatal("reused feedback ID did not receive new demand")
	}
}

func TestVirtualTextureFeedbackBinding(t *testing.T) {
	d := ShaderData{Name: "pbr"}
	if err := ReflectShader(&d, map[string][]byte{
		"Vertex": stockStage(t, "pbr.vert"), "Fragment": stockStage(t, "pbr.frag"),
	}); err != nil {
		t.Fatal(err)
	}
	// Both buffers are runtime-sized uint arrays. Feedback alone must be
	// writable, and the optimized SPIR-V need not retain the variable name.
	for i := range d.LayoutGroups {
		group := &d.LayoutGroups[i]
		if group.Type != "Fragment" {
			continue
		}
		for _, l := range group.Layouts {
			if !l.isSkyField() {
				continue
			}
			l.Name = ""
			l.Binding = virtualFeedbackBinding
			if validateDrawBinding("Fragment", "pbr", l) == nil {
				t.Fatal("accepted read-only feedback")
			}
			l.NonWritable = false
			if validateDrawBinding("Vertex", "pbr", l) == nil {
				t.Fatal("accepted vertex-stage feedback")
			}
			group.Layouts = append(group.Layouts, l)
			break
		}
	}
	sd := d.Compile()
	if !sd.virtualFeedback || sd.DescriptorCount(30, vc.DescriptorTypeStorageBuffer) != 1 || len(sd.DrawBuffers()) != 0 {
		t.Fatal("feedback was not recognized as a frame-owned storage buffer")
	}
	if err := validateStages(d.LayoutGroups, "pbr"); err != nil {
		t.Fatal(err)
	}
}

func TestWriteRegionsPaddedRGBA(t *testing.T) {
	var g GPUDevice
	src := image.NewNRGBA(image.Rect(0, 0, 9, 9)).SubImage(image.Rect(3, 2, 7, 5)).(*image.NRGBA)
	for i := range src.Pix {
		src.Pix[i] = byte(i + 1)
	}
	texture := &Texture{}
	pixels := make([]byte, 4*3*4)
	texture.replacePixels(textures.TextureData{Width: 4, Height: 3, Mem: pixels, InternalFormat: textures.TextureInputTypeRgba8})
	r := image.Rect(4, 3, 6, 5)
	if texture.WriteRegions(&g, src, []image.Rectangle{r, image.Rect(0, 0, 1, 1)}) == nil || !bytes.Equal(pixels, make([]byte, len(pixels))) {
		t.Fatal("invalid batch partly changed pending upload")
	}
	if err := texture.WriteRegions(&g, src, []image.Rectangle{r}); err != nil {
		t.Fatal(err)
	}
	want := make([]byte, len(pixels))
	copy(want[20:28], src.Pix[40:48])
	copy(want[36:44], src.Pix[76:84])
	if !bytes.Equal(pixels, want) {
		t.Fatal("pending texture patch failed")
	}
	texture.takePendingData()
	texture.Format = gpu_types.FormatR8g8b8a8Srgb
	texture.Image.Handle = unsafe.Pointer(new(int))
	if err := texture.WriteRegions(&g, src, []image.Rectangle{r}); err != nil {
		t.Fatal(err)
	}
	clear(src.Pix)
	if size := g.pendingImageWriteBytes(); size != 16 {
		t.Fatalf("staged %d bytes for 2x2 patch", size)
	}
	req := g.pendingImageWrites[0].requests[0]
	if req.Region.X() != 1 || req.Region.Y() != 1 || !bytes.Equal(req.Pixels, append(slices.Clone(want[20:28]), want[36:44]...)) {
		t.Fatal("incorrect resident region or aliased source")
	}
}
