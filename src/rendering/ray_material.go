package rendering

import (
	"encoding/binary"
	"math"
	"slices"

	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

// Capture independent values before simulation can change a shader instance.
// Material is the shared texture set, not the per-object shader data.
type rayMaterialSource struct {
	material                            *Material
	tint, metallic, roughness, emissive uint32
	studio                              *materials.RaySurface
	tintGB, emissionGB                  [2]uint32
	occlusion                           uint32
}

func raySource(mat *Material, item DrawInstance) rayMaterialSource {
	tint, factors := matrix.ColorWhite(), matrix.Vec4{1, 1, 0, 1}
	switch s := item.(type) {
	case interface {
		RayPBRFactors() (matrix.Color, matrix.Vec4)
	}:
		tint, factors = s.RayPBRFactors()
	case *PropertyDrawInstance:
		s.refresh(s.source.current.Load())
		if mat != nil && mat.Shader != nil {
			if modules := mat.Shader.data.modules; modules != nil && modules.ray != nil {
				return studioRaySource(mat, s, modules.ray)
			}
		}
		// Reflected versions of the two stock PBR vertex shaders have
		// the model followed by color and meRoEmAo in their raster record.
		const start = int(ShaderBaseDataSize / 4)
		if len(s.record) >= start+8 {
			for i := range 4 {
				tint[i] = math.Float32frombits(s.record[start+i])
				factors[i] = matrix.Float(math.Float32frombits(s.record[start+4+i]))
			}
		}
	}
	var rgba uint32
	for i, c := range tint {
		rgba |= uint32(min(1, max(0, c))*255+0.5) << (8 * i)
	}
	return rayMaterialSource{material: mat, tint: rgba, metallic: math.Float32bits(float32(factors[0])),
		roughness: math.Float32bits(float32(factors[1])), emissive: math.Float32bits(float32(factors[2]))}
}

// Read the current reflected draw, including inherited overrides. Keep full
// color factors here: Studio can multiply a dim texture by a value above one
// before clamping the result, and emission is unbounded.
func studioRaySource(mat *Material, d *PropertyDrawInstance, r *materials.RaySurface) rayMaterialSource {
	scale := func(v materials.RayValue) float32 {
		if v.Scale != 0 {
			return math.Float32frombits(d.words(v.Scale - 1)[0])
		}
		return 1
	}
	scalar := func(v materials.RayValue) uint32 {
		return math.Float32bits(float32(v.Factor[0]) * scale(v))
	}
	color := func(v materials.RayValue) (uint32, [2]uint32) {
		var rgb [3]uint32
		f := scale(v)
		for i, c := range v.Factor {
			x := float32(c) * f
			if v.Tint != 0 {
				x *= math.Float32frombits(d.words(v.Tint - 1)[i])
			}
			rgb[i] = math.Float32bits(x)
		}
		return rgb[0], [2]uint32{rgb[1], rgb[2]}
	}
	s := rayMaterialSource{material: mat, studio: r, metallic: scalar(r.Metallic),
		roughness: scalar(r.Roughness), occlusion: scalar(r.Occlusion)}
	s.tint, s.tintGB = color(r.Base)
	s.emissive, s.emissionGB = color(r.Emission)
	return s
}

// A secondary ray lacks the primary pixel derivatives needed for anisotropic
// filtering. Keep a bounded RGBA8 tile per texture and bilinearly filter it
// in ray_material.glsl. The default 128x128 limit costs at most 64 KiB per
// unique image and does not require Vulkan descriptor indexing.
const rayTileSide = 128

type rayImage struct {
	sourceWidth, sourceHeight int
	width, height             int
	pixels                    []uint32
}

func rayTexel(i, size, sourceSize int) int { return ((2*i + 1) * sourceSize) / (2 * size) }

func newRayImage(w, h int, pixels []byte) *rayImage {
	if w <= 0 || h <= 0 || w > len(pixels)/4/h {
		return nil
	}
	img := &rayImage{sourceWidth: w, sourceHeight: h, width: min(w, rayTileSide), height: min(h, rayTileSide)}
	img.pixels = make([]uint32, img.width*img.height)
	for y := range img.height {
		row := rayTexel(y, img.height, h) * w
		for x := range img.width {
			i := row + rayTexel(x, img.width, w)
			img.pixels[y*img.width+x] = binary.LittleEndian.Uint32(pixels[i*4:])
		}
	}
	return img
}

// The image write queue checks all source rectangles before calling this.
// Copy only if a texel actually changed. The prior version may still be
// referenced by a captured frame.
func (img *rayImage) updated(requests []stagedImageWrite) *rayImage {
	out := img
	for _, r := range requests {
		x0, y0 := int(r.Region.X()), int(r.Region.Y())
		w, h := int(r.Region.Width()), int(r.Region.Height())
		for y := range img.height {
			sy := rayTexel(y, img.height, img.sourceHeight) - y0
			if sy < 0 || sy >= h {
				continue
			}
			for x := range img.width {
				sx := rayTexel(x, img.width, img.sourceWidth) - x0
				if sx < 0 || sx >= w {
					continue
				}
				c := binary.LittleEndian.Uint32(r.Pixels[(sy*w+sx)*4:])
				i := y*img.width + x
				if c != out.pixels[i] {
					if out == img {
						clone := *img
						clone.pixels = slices.Clone(img.pixels)
						out = &clone
					}
					out.pixels[i] = c
				}
			}
		}
	}
	return out
}
