//go:build debug && editor

package integration_testing

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
	"kaijuengine.com/tools/jungle"
)

// Decode and upload each texture recipe once, even when several materials
// or prototypes reference the same source. Instance factors remain separate.
func jungleSceneMaterial(host *engine.Host, root string, mat jungle.Material, maxSize int) (*rendering.Material, *shader_data_registry.ShaderDataPBR, error) {
	s, err := mat.Surface()
	if err != nil {
		return nil, nil, err
	}
	// The cooker forces unlinked alpha to one. Keep actual cutouts
	// two-sided and use depth-writing, unblended PBR for solid surfaces.
	name := "pbr_opaque.material"
	if s.Masked {
		name = "pbr_masked.material"
	}
	material, err := host.MaterialCache().Material(name)
	if err != nil {
		return nil, nil, err
	}
	output := jungleOutput(root)
	slots, err := s.Textures(root, output, maxSize)
	if err != nil {
		return nil, nil, err
	}
	images := make([]*rendering.Texture, 4)
	cache := host.TextureCache()
	const filter = textures.TextureFilterLinear
	for i, slot := range slots {
		if tex, ok := cache.Find(slot.Key(), filter); ok {
			images[i] = tex
			continue
		}
		img, err := slot.Load(output)
		if err != nil {
			return nil, nil, err
		}
		images[i], err = cache.InsertRawLinearTextureWithPriority(slot.Key(), img.Pix, img.Rect.Dx(), img.Rect.Dy(), filter, rendering.TextureUploadPriorityHigh)
		if err != nil {
			return nil, nil, err
		}
	}
	images[3], err = cache.Texture(assets.TextureBlankSquare, filter)
	if err != nil {
		return nil, nil, err
	}
	sd := shader_data_registry.Create("pbr").(*shader_data_registry.ShaderDataPBR)
	sd.VertColors = s.Color
	sd.MeRoEmAo[0], sd.MeRoEmAo[1] = s.MetallicFactor, s.RoughnessFactor
	if s.Masked && (s.Transmission != "" || s.TransmissionWeight > 0) {
		sd.Flags |= shader_data_registry.ShaderDataPBRFlagTransmission
	}
	return material.CreateInstance(images), sd, nil
}
