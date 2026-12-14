package jungle

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"kaijuengine.com/matrix"
)

func TestSeparateOpacityAndSurfaceDefaults(t *testing.T) {
	var m Material
	err := json.Unmarshal([]byte(`{"alphaLinked":true,"nodes":[
		{"type":"OUTPUT_MATERIAL","name":"out","is_active_output":true,"inputs":{"Surface":{"node":"surface","output":"BSDF"}}},
		{"type":"BSDF_PRINCIPLED","name":"surface","inputs":{
			"Base Color":[0.25,0.5,1,1],"Alpha":{"node":"opacity","output":"Color"},
			"Metallic":0,"Roughness":0.75,"Normal":[0,0,0]}},
		{"type":"TEX_IMAGE","name":"opacity","path":"mask.png","colorSpace":"sRGB"}
	]}`), &m)
	if err != nil {
		t.Fatal(err)
	}
	s, err := m.Surface()
	if err != nil {
		t.Fatal(err)
	}
	if !s.Masked || s.Opacity != "mask.png" || s.Color != (matrix.Color{.25, .5, 1, 1}) || s.MetallicFactor != 0 || s.RoughnessFactor != .75 {
		t.Fatalf("incorrect constants %+v", s)
	}
	root := t.TempDir()
	mask := image.NewGray(image.Rect(0, 0, 2, 1))
	mask.Pix[1] = 200
	var compressed bytes.Buffer
	if err := png.Encode(&compressed, mask); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, s.Opacity), compressed.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	slots, err := s.Textures(root, root, 4)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range [][]byte{{255, 255, 255, 0, 255, 255, 255, 200}, {128, 128, 255, 255}, {255, 255, 255, 0}} {
		for range 2 {
			got, err := slots[i].Load(root)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Pix, want) {
				t.Fatalf("slot %d: got %v, want %v", i, got.Pix, want)
			}
		}
	}
	s.Opacity, s.Masked = "", false
	opaque, err := s.Textures(root, root, 4)
	if err != nil {
		t.Fatal(err)
	}
	if opaque[0].Key() == slots[0].Key() || opaque[1].Key() != slots[1].Key() {
		t.Fatal("incorrect texture cache sharing")
	}
}

func TestJungleTransmissionAndNormalPacking(t *testing.T) {
	root := t.TempDir()
	write := func(name string, pixels ...byte) {
		t.Helper()
		img := image.NewNRGBA(image.Rect(0, 0, len(pixels)/4, 1))
		copy(img.Pix, pixels)
		var data bytes.Buffer
		if err := png.Encode(&data, img); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), data.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("transmission.png", 128, 128, 128, 0, 0, 255, 0, 255)
	write("normal.png", 100, 200, 240, 255)
	write("roughness.png", 124, 124, 124, 255, 40, 40, 40, 255)
	write("metallic.png", 24, 24, 24, 255, 50, 50, 50, 255)
	s := Surface{Masked: true, Transmission: "transmission.png", TransmissionSRGB: true, NormalStrength: 1,
		PBRMaps: PBRMaps{Normal: "normal.png", Roughness: "roughness.png", Metallic: "metallic.png"}}
	load := func(slot int, want ...byte) string {
		t.Helper()
		slots, err := s.Textures(root, root, 4)
		if err != nil {
			t.Fatal(err)
		}
		got, err := slots[slot].Load(root)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.Pix, want) {
			t.Fatalf("slot %d: got %v, want %v", slot, got.Pix, want)
		}
		return slots[slot].Key()
	}
	load(1, 100, 55, 240, 255)
	s.NormalStrength = 0
	load(1, 128, 128, 255, 255)
	srgb := load(2, 255, 124, 24, 55, 255, 40, 50, 182)
	s.TransmissionSRGB = false
	if load(2, 255, 124, 24, 128, 255, 40, 50, 182) == srgb {
		t.Fatal("transmission color spaces shared a cache key")
	}
	s.Roughness, s.Metallic = "", ""
	load(2, 255, 255, 255, 128, 255, 255, 255, 182)
	s.Transmission, s.TransmissionWeight = "", .25
	load(2, 255, 255, 255, 64)
	s.TransmissionWeight = 0
	load(2, 255, 255, 255, 0)
}

func TestJungleSceneTextures(t *testing.T) {
	root, output := os.Getenv("KAIJU_JUNGLE"), os.Getenv("KAIJU_JUNGLE_OUTPUT")
	if root == "" || output == "" {
		t.Skip("set KAIJU_JUNGLE and KAIJU_JUNGLE_OUTPUT to cook the full scene")
	}
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	mats := map[int]bool{}
	jobs := map[string]SurfaceTexture{}
	masks, transmissionMaps := 0, 0
	for _, mesh := range s.Meshes {
		for _, section := range mesh.Sections {
			id := section.Material
			if mats[id] {
				continue
			}
			mats[id] = true
			surface, err := s.Materials[id].Surface()
			if err != nil {
				t.Fatal(err)
			}
			if surface.Masked {
				masks++
			}
			if surface.Transmission != "" {
				transmissionMaps++
			}
			slots, err := surface.Textures(root, output, 1024)
			if err != nil {
				t.Fatal(err)
			}
			for _, slot := range slots {
				jobs[slot.Key()] = slot
			}
		}
	}
	if len(mats) != 111 || masks != 13 || transmissionMaps != 9 {
		t.Fatalf("%d materials, %d masks, %d transmission maps", len(mats), masks, transmissionMaps)
	}
	var bytes atomic.Int64
	queue := make(chan SurfaceTexture)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for slot := range queue {
				img, err := slot.Load(output)
				if err != nil {
					t.Error(err)
					continue
				}
				bytes.Add(int64(len(img.Pix)))
				if img.Rect.Dx() > 1024 || img.Rect.Dy() > 1024 {
					t.Error(slot.path, "size exceeded")
				}
				if slot.masked {
					transparent, opaque := false, false
					for i := 3; i < len(img.Pix); i += 4 {
						transparent = transparent || img.Pix[i] < 128
						opaque = opaque || img.Pix[i] >= 128
					}
					if !transparent || !opaque {
						t.Error(slot.path, "missing alpha coverage")
					}
				}
				if slot.transmission != "" {
					var lightest byte
					for i := 3; i < len(img.Pix); i += 4 {
						lightest = max(lightest, img.Pix[i])
					}
					if lightest == 0 {
						t.Error(slot.transmission, "no transmission")
					}
				}
			}
		})
	}
	for _, slot := range jobs {
		queue <- slot
	}
	close(queue)
	wg.Wait()
	t.Logf("%d materials, %d masks, %d unique maps, %d upload bytes", len(mats), masks, len(jobs), bytes.Load())
}
