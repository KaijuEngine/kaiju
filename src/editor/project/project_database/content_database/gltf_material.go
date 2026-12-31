// Copyright (c) 2015-present Brent Farris. MIT License.

package content_database

import (
	"context"
	"encoding/json"
	"fmt"

	"kaijuengine.com/editor/authoring/materialcook"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// Keep texture data linear until the graph explicitly decodes color channels.
// The alpha of a base color texture is linear, even for an sRGB image.
type gltfGraph struct {
	doc     map[string]any
	graph   m.Document
	imageID func(int) string
	uv1     bool
}

func gltfNumber(obj map[string]any, key string, fallback matrix.Float) matrix.Float {
	if x, ok := meshFastFloat(obj[key]); ok {
		return x
	}
	return fallback
}

func gltfObject(doc map[string]any, key string, index int) map[string]any {
	a := meshFastArrayField(doc, key)
	if index < 0 || index >= len(a) {
		return nil
	}
	obj, _ := meshFastMap(a[index])
	return obj
}

func gltfExtension(obj map[string]any, key string) map[string]any {
	ext, _ := meshFastMap(obj["extensions"])
	result, _ := meshFastMap(ext[key])
	return result
}

func (b *gltfGraph) parameter(id string, typ m.Type, asset string, values ...matrix.Float) string {
	b.graph.Parameters = append(b.graph.Parameters, m.Parameter{ID: id, Type: typ, Asset: asset, Default: values, Group: "glTF"})
	b.graph.Nodes = append(b.graph.Nodes, m.Node{ID: id, Op: "param", Ref: id})
	return id
}

func (b *gltfGraph) op(id, op string, args ...string) string {
	b.graph.Nodes = append(b.graph.Nodes, m.Apply(id, op, args...))
	return id
}

func (b *gltfGraph) sample(id string, info map[string]any) (string, error) {
	if info == nil {
		return "", nil
	}
	idx, ok := meshFastIntField(info, "index")
	if !ok {
		return "", fmt.Errorf("%s: missing texture index", id)
	}
	texture := gltfObject(b.doc, "textures", idx)
	image, ok := meshFastGLTFTextureImage(b.doc, idx)
	if !ok {
		if gltfExtension(texture, "KHR_texture_basisu") != nil {
			return "", fmt.Errorf("%s: unsupported KHR_texture_basisu texture %d without fallback", id, idx)
		}
		return "", fmt.Errorf("%s: missing texture source %d", id, idx)
	}
	asset := b.imageID(image)
	if asset == "" {
		return "", fmt.Errorf("%s: unresolved image %d", id, image)
	}
	var sampler map[string]any
	if i, ok := meshFastIntField(texture, "sampler"); ok {
		sampler = gltfObject(b.doc, "samplers", i)
	}
	filter := "Linear"
	if gltfNumber(sampler, "magFilter", 9729) == 9728 {
		filter = "Nearest"
	}
	tex := b.parameter(id+"Map", m.Texture2D, asset)
	smp := b.parameter(id+"Filter", m.Sampler, filter)
	channel, _ := meshFastIntField(info, "texCoord")
	x := gltfExtension(info, "KHR_texture_transform")
	if alt, ok := meshFastIntField(x, "texCoord"); ok {
		channel = alt
	}
	uv := "uv"
	switch channel {
	case 0:
	case 1:
		if !b.uv1 {
			b.op("uv1", "interpolate", b.op("secondary", "uv1"))
			b.uv1 = true
		}
		uv = "uv1"
	default:
		return "", fmt.Errorf("%s: unsupported TEXCOORD_%d", id, channel)
	}
	if x != nil {
		vec := func(key string, def matrix.Float) string {
			v := matrix.Vec2{def, def}
			if a := meshFastArrayField(x, key); len(a) == 2 {
				for i := range v {
					v[i], _ = meshFastFloat(a[i])
				}
			}
			return b.parameter(id+"_"+key, m.Vec2, "", v[:]...)
		}
		uv = b.op(id+"UV", "transform_uv", uv, vec("scale", 1), b.parameter(id+"_rotation", m.Float, "", gltfNumber(x, "rotation", 0)), vec("offset", 0))
	}
	wrap := []matrix.Float{gltfNumber(sampler, "wrapS", 10497), gltfNumber(sampler, "wrapT", 10497)}
	if wrap[0] != 10497 || wrap[1] != 10497 {
		var coords [2]string
		for i, key := range []string{"x", "y"} {
			coord := b.op(id+key, key, uv)
			switch wrap[i] {
			case 33071:
				coord = b.op(id+key+"Clamp", "saturate", coord)
			case 33648:
				b.graph.Nodes = append(b.graph.Nodes, m.Constant(id+key+"Half", m.Float, .5), m.Constant(id+key+"Two", m.Float, 2), m.Constant(id+key+"One", m.Float, 1))
				half := b.op(id+key+"Scaled", "mul", coord, id+key+"Half")
				period := b.op(id+key+"Period", "mul", b.op(id+key+"Frac", "fract", half), id+key+"Two")
				coord = b.op(id+key+"Mirror", "one_minus", b.op(id+key+"Abs", "abs", b.op(id+key+"Center", "sub", period, id+key+"One")))
			}
			coords[i] = coord
		}
		uv = b.op(id+"Wrapped", "make_uv", coords[:]...)
	}
	return b.op(id+"Sample", "sample", tex, smp, uv), nil
}

// Points and lines have no surface from which to generate missing normals or tangents.
type gltfMaterialGeometry struct {
	topology                       string
	skinned, noNormals, noTangents bool
}

func gltfStudioMaterial(doc, mat map[string]any, geometry gltfMaterialGeometry, imageID func(int) string) (ms.State, error) {
	s := ms.State{PBR: true, Skinned: geometry.skinned, Blend: "opaque", Cutoff: .5, Shadows: geometry.topology == "", Topology: geometry.topology}
	s.TwoSided, _ = mat["doubleSided"].(bool)
	switch mat["alphaMode"] {
	case "MASK":
		s.Cutoff = gltfNumber(mat, "alphaCutoff", .5)
		if s.Cutoff > 0 {
			s.Blend = "masked"
		}
	case "BLEND":
		s.Blend = "transparent"
		s.Shadows = false
	}
	domain := m.DomainSurface
	unlit := gltfExtension(mat, "KHR_materials_unlit") != nil
	if unlit || geometry.noNormals {
		domain = m.DomainUnlit
		s.PBR = false
	}
	name, _ := meshFastStringField(mat, "name")
	if ms.ValidateName(name) != nil || name == "" {
		name = "glTF Material"
	}
	b := gltfGraph{doc: doc, graph: m.New(name, domain), imageID: imageID}
	pbr, _ := meshFastMap(mat["pbrMetallicRoughness"])
	tint, ok := meshFastVec4Field(pbr, "baseColorFactor")
	if !ok {
		tint = matrix.Vec4{1, 1, 1, 1}
	}
	b.op("uv", "uv")
	vertex := b.op("vertex", "vertex_color")
	color := b.op("tinted", "mul", b.op("vertexRGB", "rgb", vertex), b.parameter("baseColor", m.Color, "", tint[:3]...))
	alpha := b.op("coverage", "mul", b.op("vertexAlpha", "w", vertex), b.parameter("opacity", m.Float, "", tint[3]))
	info, _ := meshFastMap(pbr["baseColorTexture"])
	base, err := b.sample("base", info)
	if err != nil {
		return s, err
	}
	if base != "" {
		color = b.op("albedo", "mul", color, b.op("linearBase", "srgb_to_linear", b.op("baseRGB", "rgb", base)))
		alpha = b.op("alpha", "mul", alpha, b.op("baseAlpha", "w", base))
	}
	out := b.graph.Outputs
	out["color"] = color
	if s.Blend != "opaque" {
		out["opacity"] = alpha
	}
	if s.PBR {
		metal := b.parameter("metallic", m.Float, "", gltfNumber(pbr, "metallicFactor", 1))
		rough := b.parameter("roughness", m.Float, "", gltfNumber(pbr, "roughnessFactor", 1))
		info, _ = meshFastMap(pbr["metallicRoughnessTexture"])
		mr, err := b.sample("metalRough", info)
		if err != nil {
			return s, err
		}
		if mr != "" {
			metal = b.op("metalness", "mul", metal, b.op("metalChannel", "z", mr))
			rough = b.op("surfaceRoughness", "mul", rough, b.op("roughChannel", "y", mr))
		}
		out["metallic"], out["roughness"] = metal, rough
		info, _ = meshFastMap(mat["occlusionTexture"])
		ao, err := b.sample("occlusion", info)
		if err != nil {
			return s, err
		}
		if ao != "" {
			b.graph.Nodes = append(b.graph.Nodes, m.Constant("white", m.Float, 1))
			out["occlusion"] = b.op("ambient", "mix", "white", b.op("occlusionR", "x", ao), b.parameter("strength", m.Float, "", gltfNumber(info, "strength", 1)))
		}
		if !geometry.noTangents {
			info, _ = meshFastMap(mat["normalTexture"])
			normal, err := b.sample("normal", info)
			if err != nil {
				return s, err
			}
			if normal != "" {
				out["normal_map"] = b.op("scaledNormal", "scale_normal_map", normal, b.parameter("normalScale", m.Float, "", gltfNumber(info, "scale", 1)))
			}
		}
	}
	if !unlit {
		factor := meshFastVec3Field(mat, "emissiveFactor", matrix.Vec3{})
		emission := b.parameter("emissive", m.Color, "", factor[:]...)
		info, _ = meshFastMap(mat["emissiveTexture"])
		light, err := b.sample("emission", info)
		if err != nil {
			return s, err
		}
		if light != "" {
			emission = b.op("radiance", "mul", emission, b.op("linearLight", "srgb_to_linear", b.op("lightRGB", "rgb", light)))
		}
		if geometry.noNormals {
			out["color"] = b.op("litColor", "add", color, emission)
		} else {
			out["emission"] = emission
		}
	}
	ms.Arrange(&b.graph)
	s.Doc = b.graph
	return s, ms.ValidateMetadata(s)
}

func gltfVariants(doc, primitive map[string]any, old map[string]string, bind func(int, string) (string, error)) (map[string]string, error) {
	const key = "KHR_materials_variants"
	root := gltfExtension(doc, key)
	var out map[string]string
	for _, raw := range meshFastArrayField(gltfExtension(primitive, key), "mappings") {
		mapping, _ := meshFastMap(raw)
		mat, ok := meshFastIntField(mapping, "material")
		if !ok || mat < 0 {
			return nil, fmt.Errorf("invalid variant material")
		}
		for _, value := range meshFastArrayField(mapping, "variants") {
			i, ok := meshFastInt(value)
			name, _ := meshFastStringField(gltfObject(root, "variants", i), "name")
			if !ok || name == "" || out[name] != "" {
				return nil, fmt.Errorf("invalid or duplicate material variant %v", value)
			}
			id, err := bind(mat, old[name])
			if err != nil {
				return nil, err
			}
			if out == nil {
				out = map[string]string{}
			}
			out[name] = id
		}
	}
	return out, nil
}

func cookGLTFMaterial(batch *materialcook.Batch, s ms.State, id string) ([]byte, error) {
	opt := materialcook.Options(s, id)
	data, err := batch.Build(context.Background(), s.Doc, opt)
	if err != nil {
		return nil, err
	}
	if err = data.ValidateProgram(); err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		rendering.MaterialData
		Studio ms.State
	}{data, s})
}
