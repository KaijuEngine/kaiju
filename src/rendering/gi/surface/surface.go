// Package surface binds static world triangles to a Kaiju opaque GI draw.
// It is opt-in and does not change standard material pipelines.
package surface

import (
	_ "embed"
	"errors"
	"math"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/textures"
)

//go:generate glslc -O lattice.vert -o lattice.vert.spv
//go:generate glslc -O lattice.frag -o lattice.frag.spv

//go:embed lattice.vert.spv
var vertex []byte

//go:embed lattice.frag.spv
var fragment []byte

const width = 256

type Mode int

const (
	Combined Mode = iota
	Direct
	Indirect
)

type Surface struct {
	Mesh     *rendering.Mesh
	Material *rendering.Material
	Instance *rendering.PropertyDrawInstance
	texture  *rendering.Texture
	pixels   []byte
	count    int
}

// New binds one immutable snapshot under a unique cache key. Keep the entity
// transform identity. The caches own its mesh, program and texture. Destroy
// Instance when removing the draw. Leave existing draws intact on error.
func New(key string, tris []gi.Triangle, n int, meshes *rendering.MeshCache, materials *rendering.MaterialCache, tex *rendering.TextureCache) (*Surface, error) {
	if key == "" || n < 1 || n > 128 || len(tris) < 1 || len(tris) > (1<<18)/gi.Stride(n) {
		return nil, errors.New("GI: invalid surface")
	}
	if _, ok := meshes.FindMesh(key); ok {
		return nil, errors.New("GI: surface key already bound")
	}
	mat, err := program(materials)
	if err != nil {
		return nil, err
	}
	inst, err := mat.NewInstance()
	if err != nil {
		return nil, err
	}
	if err = inst.SetVec4("settings", matrix.Vec4{matrix.Float(n)}); err != nil {
		inst.Destroy()
		return nil, err
	}
	s := &Surface{Instance: inst, count: len(tris) * gi.Stride(n)}
	height := (s.count + width - 1) / width
	s.pixels = make([]byte, 4*width*height)
	s.texture, err = tex.InsertRawLinearTextureWithPriority(key+".gi.raw", s.pixels, width, height, textures.TextureFilterNearest, rendering.TextureUploadPriorityNormal)
	if err != nil {
		inst.Destroy()
		return nil, err
	}
	s.Material = mat.CreateInstance([]*rendering.Texture{s.texture})
	verts := make([]rendering.Vertex, 0, len(tris)*3)
	indices := make([]uint32, 0, len(tris)*3)
	for i, t := range tris {
		normal := t.P[1].Subtract(t.P[0]).Cross(t.P[2].Subtract(t.P[0])).Normal()
		for j, uv := range [...]matrix.Vec2{{0, 0}, {1, 0}, {0, 1}} {
			indices = append(indices, uint32(len(verts)))
			verts = append(verts, rendering.Vertex{Position: t.P[j], Normal: normal, UV0: uv, Color: matrix.Color{float32(i * gi.Stride(n)), 0, 0, 1}})
		}
	}
	s.Mesh = meshes.Mesh(key, verts, indices)
	return s, nil
}

func program(cache *rendering.MaterialCache) (*rendering.Material, error) {
	const name = "material/kaiju-gi-lattice"
	if mat, ok := cache.FindMaterial(name); ok {
		return mat, nil
	}
	sd := rendering.ShaderData{Name: name, Vertex: "lattice.vert", Fragment: "lattice.frag", VertexSpv: name + ".vert.spv", FragmentSpv: name + ".frag.spv", SamplerLabels: []string{"radiance"},
		Properties: []rendering.ShaderProperty{{ID: "settings", Label: "Settings", Type: "vec4", Location: 12, Parameter: true, Visible: true, Default: []float64{0, 0, 0, 0}}}}
	layout, err := rendering.MaterialRecord(sd.Properties)
	if err != nil {
		return nil, err
	}
	sd.InstanceLayout = layout
	if err = rendering.ReflectShader(&sd, map[string][]byte{"Vertex": vertex, "Fragment": fragment}); err != nil {
		return nil, err
	}
	return cache.InstallProgram(rendering.MaterialData{RenderPass: "opaque.renderpass", ShaderPipeline: "basic.shaderpipeline", TwoSided: true,
		Textures: []rendering.MaterialTextureData{{Label: "radiance", Texture: assets.TextureSquare, Filter: "Nearest"}},
		Program:  &rendering.MaterialProgram{Version: rendering.MaterialProgramVersion, Surface: rendering.MaterialModule{Shader: sd, Vertex: vertex, Fragment: fragment}}})
}

// Pack encodes linear RGB with one shared exponent per sample. Upload only
// on changes. The cache and geometry survive camera motion.
func (s *Surface) Pack(samples []gi.Sample, mode Mode) error {
	if len(samples) != s.count || mode < Combined || mode > Indirect {
		return errors.New("GI: invalid sample count or mode")
	}
	for i, v := range samples {
		c := v.Direct
		if mode == Combined {
			c = c.Add(v.Indirect)
		} else if mode == Indirect {
			c = v.Indirect
		}
		peak := float32(max(c[0], c[1], c[2]))
		// Clamp the minimum exponent before multiplying the reciprocal
		// by 255. In particular, black must never compute zero times infinity.
		exponent := max(12, int(math.Float32bits(peak)>>23)+1)
		scale := matrix.Float(math.Float32frombits(uint32(254-exponent)<<23)) * 255
		for k, x := range c {
			if !(x >= 0 && x <= 1e16) {
				return errors.New("GI: invalid sample radiance")
			}
			s.pixels[4*i+k] = byte(x*scale + .5)
		}
		s.pixels[4*i+3] = byte(exponent + 1)
	}
	return nil
}

func (s *Surface) UploadBytes() int { return len(s.pixels) }

// Upload runs synchronously on the render thread, between Pack calls.
func (s *Surface) Upload(d *rendering.GPUDevice) {
	d.TextureWritePixels(s.texture, []rendering.GPUImageWriteRequest{{Region: matrix.Vec4i{0, 0, width, int32(len(s.pixels) / (4 * width))}, Pixels: s.pixels}})
}
