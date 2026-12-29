/******************************************************************************/
/* descriptor_texture_test.go                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"testing"

	"kaijuengine.com/rendering/gpu_types"
)

func TestDescriptorTextureOrFallbackUsesReadyTexture(t *testing.T) {
	t.Parallel()

	texture := testDescriptorTexture()
	fallback := testDescriptorTexture()

	if got := descriptorTextureOrFallback(texture, fallback); got != texture {
		t.Fatalf("descriptor texture = %p, want primary %p", got, texture)
	}
}

func TestDescriptorTextureOrFallbackUsesFallbackForInvalidTexture(t *testing.T) {
	t.Parallel()

	invalid := testDescriptorTexture()
	invalid.View.Reset()
	fallback := testDescriptorTexture()

	if got := descriptorTextureOrFallback(invalid, fallback); got != fallback {
		t.Fatalf("descriptor texture = %p, want fallback %p", got, fallback)
	}
}

func TestDescriptorTextureOrFallbackRejectsInvalidFallback(t *testing.T) {
	t.Parallel()

	invalid := testDescriptorTexture()
	invalid.Sampler.Reset()

	if got := descriptorTextureOrFallback(invalid, &Texture{}); got != nil {
		t.Fatalf("descriptor texture = %p, want nil", got)
	}
}

func testDescriptorTexture() *Texture {
	return &Texture{
		TextureId: TextureId{
			Image:   gpu_types.Image{GpuHandle: gpu_types.GpuHandle{Handle: 1}},
			View:    gpu_types.ImageView{GpuHandle: gpu_types.GpuHandle{Handle: 2}},
			Sampler: gpu_types.Sampler{GpuHandle: gpu_types.GpuHandle{Handle: 3}},
		},
	}
}
