//go:build windows && amd64

package d3d12

import (
	"encoding/binary"
	"testing"
	"unsafe"

	"kaijuengine.com/rendering/dxil"
)

func TestDXRDispatchLayout(t *testing.T) {
	if unsafe.Sizeof(rayStateDesc{}) != 16 || unsafe.Sizeof(raySubobject{}) != 16 ||
		unsafe.Sizeof(rayLibraryDesc{}) != 32 || unsafe.Sizeof(rayHitGroupDesc{}) != 40 ||
		unsafe.Sizeof(dispatchRaysDesc{}) != 104 || unsafe.Offsetof(dispatchRaysDesc{}.width) != 88 {
		t.Fatal("ray structures do not match Windows x64 ABI")
	}
	s := rayState{address: 0x100000000}
	desc := s.dispatchDesc(77, 35)
	if desc.genAddress != s.address || desc.genSize != 32 || desc.miss != (rayTable{s.address + 64, 32, 32}) ||
		desc.hit != (rayTable{s.address + 128, 32, 32}) || desc.callable != (rayTable{}) ||
		desc.width != 77 || desc.height != 35 || desc.depth != 1 || desc.hit.address+desc.hit.size > s.address+rayTableBytes {
		t.Fatalf("invalid shader table regions %+v", desc)
	}
}

// Aim a perfect mirror toward a triangle lit by red ambient light. A zero
// material index selects the stock gray fallback. The right edge misses,
// and clearing the triangle's one-bit coverage mask forces all rays to miss.
func TestDXRDispatch(t *testing.T) {
	d := dxrDeviceForTest(t)
	const size = 64
	const w, h = 61, 59
	var f RayFrame
	f.Width, f.Height = w, h
	for i := range 3 {
		pixels := make([][4]float32, size*size)
		for j := range pixels {
			pixels[j] = [4]float32{3: 1}
			if i == 1 {
				pixels[j][3] = -2 // PBR receiver bits 0xc0000000
				if j%size > w/2 {
					pixels[j][0] = 3
				}
			}
			if i == 2 {
				pixels[j][2] = 1
			}
		}
		input, err := d.NewTexture2D(unsafe.Slice((*byte)(unsafe.Pointer(&pixels[0])), len(pixels)*16), size, size, RGBA32Float, false, false)
		if err != nil {
			t.Fatal(err)
		}
		defer input.Close()
		f.Textures[i] = input
	}
	f.Textures[3] = f.Textures[1]
	mesh, err := d.NewMesh([]Vertex{
		{Position: [3]float32{-1, -1, .5}},
		{Position: [3]float32{1, -1, .5}},
		{Position: [3]float32{0, 1, .5}},
	}, []uint32{0, 1, 2})
	if err != nil {
		t.Fatal(err)
	}
	defer mesh.Close()
	var blas, tlas Acceleration
	defer blas.Close()
	defer tlas.Close()
	var direct, indirect RayPass
	defer direct.Close()
	defer indirect.Close()
	lighting := [348]uint32{340: w, 341: h}
	f.Lighting = unsafe.Slice((*byte)(unsafe.Pointer(&lighting)), unsafe.Sizeof(lighting))
	f.Scene.TLAS = &tlas
	lib := dxil.LookupName("dxr_library")
	if len(lib) == 0 {
		t.Fatal("missing DXR library")
	}
	cases := []struct {
		dedicated, filtered, transparent, contact bool
	}{
		{},
		{dedicated: true},
		{filtered: true},
		{dedicated: true, filtered: true},
		{dedicated: true, transparent: true},
		{contact: true},
	}
	for i, tc := range cases {
		if err := d.Begin(size, size, [4]float32{}); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if err := d.BuildBLAS(&blas, mesh, true, false, nil); err != nil {
				t.Fatal(err)
			}
			inst := [16]uint32{0: 0x3f800000, 5: 0x3f800000, 10: 0x3f800000, 12: 0xff000001, 14: uint32(blas.Address()), 15: uint32(blas.Address() >> 32)}
			if err := d.BuildTLAS(&tlas, unsafe.Slice((*byte)(unsafe.Pointer(&inst)), 64)); err != nil {
				t.Fatal(err)
			}
		}
		mask := [13]uint32{1: 6, 2: 1, 3: 12, 4: 1, 5: 1, 12: 1}
		if tc.transparent {
			mask[12] = 0
		}
		f.Scene.Masks, err = d.stage(unsafe.Slice((*byte)(unsafe.Pointer(&mask)), unsafe.Sizeof(mask)))
		if err != nil {
			t.Fatal(err)
		}
		f.Slot = i % 2
		f.FilterPush = nil
		f.Library = nil
		f.Compute = dxil.LookupName("dxr_indirect")
		f.Resolve = dxil.LookupName("dxr_resolve")
		pass := &indirect
		push := [20]float32{0: 1, 4: 1, 5: 1, 6: 1, 7: 1, 10: 2, 11: 10, 19: 1}
		if tc.contact {
			pass = &direct
			f.Compute = dxil.LookupName("dxr_effects")
			f.Resolve = nil
			push = [20]float32{2: 1, 3: 1, 10: 2, 11: 10, 19: 1}
		}
		if tc.dedicated {
			f.Library = lib
		}
		if tc.filtered {
			push[18] = 1
			filter := push
			filter[18] = 2
			f.FilterPush = unsafe.Slice((*byte)(unsafe.Pointer(&filter)), 80)
		}
		f.Push = unsafe.Slice((*byte)(unsafe.Pointer(&push)), 80)
		out, err := d.TraceRays(pass, &f)
		if err != nil {
			t.Fatalf("trace %d: %v", i, err)
		}
		if pass.Dedicated() != tc.dedicated {
			t.Fatalf("dispatch path %d: %s", i, pass.PipelineFailure())
		}
		if tc.filtered {
			allocs := testing.AllocsPerRun(5, func() {
				if _, err := d.TraceRays(pass, &f); err != nil {
					t.Fatal(err)
				}
			})
			if allocs != 0 {
				t.Errorf("warm ray dispatch allocated %v times", allocs)
			}
		}
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
		if pass.OutputBytes() != size*size*8 || (tc.filtered && pass.HistoryBytes() != size*size*20) || (i == 0 && pass.HistoryBytes() != 0) {
			t.Fatalf("frame %d output %d history %d", i, pass.OutputBytes(), pass.HistoryBytes())
		}
		pixels, err := d.ReadTexture(out, 0, 0, w, h)
		if err != nil {
			t.Fatal(err)
		}
		hit := binary.LittleEndian.Uint16(pixels)
		miss := binary.LittleEndian.Uint16(pixels[len(pixels)-8:])
		switch {
		case tc.contact:
			// The contact shadow leaves about 25% visibility.
			if hit < 0x3300 || hit > 0x3500 || miss != 0x3c00 {
				t.Fatalf("contact hit %x miss %x", hit, miss)
			}
		case tc.transparent:
			if hit != 0 || miss != 0 {
				t.Fatalf("transparent hit %x miss %x", hit, miss)
			}
		default:
			// Red = .5 albedo * .04 Fresnel, allowing packed history precision.
			if hit < 0x24f0 || hit > 0x2530 || miss != 0 || binary.LittleEndian.Uint16(pixels[2:]) != 0 {
				t.Fatalf("frame %d hit %x miss %x, RGBA16F %x", i, hit, miss, pixels[:8])
			}
		}
	}
}
