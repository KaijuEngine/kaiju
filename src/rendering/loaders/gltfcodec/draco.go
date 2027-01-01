// Copyright (c) 2015-present Brent Farris. MIT License.
package gltfcodec

import (
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"

	"kaijuengine.com/rendering/loaders/gltfcodec/internal/draco"
)

const dracoExtension = "KHR_draco_mesh_compression"

// DecodeDraco expands compressed primitives into standard glTF accessors.
// Use private copies of the accessor descriptors: two primitives may share
// a fallback accessor, and each Draco payload has its own attribute IDs.
func DecodeDraco(doc map[string]any, buffers *[][]byte) error {
	meshes, _ := doc["meshes"].([]any)
	accessors, _ := doc["accessors"].([]any)
	views, _ := doc["bufferViews"].([]any)
	sources, _ := doc["buffers"].([]any)
	// Input references cannot address outputs appended by earlier primitives.
	originalViews, originalAccessors, originalBuffers := views, accessors, *buffers
	remaining := 512 << 20 // Total decoded output, separate from the per-stream codec limits.
	for mi := range meshes {
		primitives, _ := atObject(meshes, mi)["primitives"].([]any)
		for pi := range primitives {
			prim := atObject(primitives, pi)
			extensions, _ := prim["extensions"].(map[string]any)
			raw, ok := extensions[dracoExtension]
			if !ok {
				continue
			}
			ext, _ := raw.(map[string]any)
			if len(sources) != len(*buffers) {
				return fmt.Errorf("%s: mismatched buffer table", dracoExtension)
			}
			stream := atObject(originalViews, valueInt(ext["bufferView"]))
			src, size := valueInt(stream["buffer"]), valueInt(stream["byteLength"])
			off := 0
			if v, exists := stream["byteOffset"]; exists {
				off = valueInt(v)
			}
			if src < 0 || src >= len(originalBuffers) || off < 0 || size <= 0 || size > len(originalBuffers[src])-off {
				return fmt.Errorf("mesh %d primitive %d %s: invalid compressed buffer view", mi, pi, dracoExtension)
			}
			payload := originalBuffers[src][off : off+size]
			out, err := decodeDracoPrimitive(payload, originalAccessors, prim, ext, remaining)
			if err != nil {
				return fmt.Errorf("mesh %d primitive %d %s: %w", mi, pi, dracoExtension, err)
			}
			remaining -= len(out.data)
			attrs, _ := prim["attributes"].(map[string]any)
			for _, part := range out.parts {
				part.view["buffer"] = len(*buffers)
				part.accessor["bufferView"] = len(views)
				delete(part.accessor, "byteOffset")
				views = append(views, part.view)
				if part.semantic == "" {
					prim["indices"] = len(accessors)
				} else {
					attrs[part.semantic] = len(accessors)
				}
				accessors = append(accessors, part.accessor)
			}
			prim["mode"] = 4 // Draco returns triangles even when the original mode was TRIANGLE_STRIP.
			delete(extensions, dracoExtension)
			if len(extensions) == 0 {
				delete(prim, "extensions")
			}
			*buffers = append(*buffers, out.data)
			sources = append(sources, map[string]any{"byteLength": len(out.data)})
			doc["buffers"], doc["accessors"], doc["bufferViews"] = sources, accessors, views
		}
	}
	return nil
}

type dracoPart struct {
	semantic       string
	accessor, view map[string]any
}

type dracoOutput struct {
	data  []byte
	parts []dracoPart
}

func decodeDracoPrimitive(data []byte, accessors []any, prim, ext map[string]any, remaining int) (*dracoOutput, error) {
	mode := 4
	if v, ok := prim["mode"]; ok {
		mode = valueInt(v)
	}
	if mode != 4 && mode != 5 {
		return nil, errors.New("expected triangles or triangle strip")
	}
	attrs, _ := prim["attributes"].(map[string]any)
	ids, _ := ext["attributes"].(map[string]any)
	if len(ids) == 0 {
		return nil, errors.New("missing compressed attributes")
	}
	names := slices.Sorted(maps.Keys(ids))
	limits := draco.DefaultLimits
	for i, name := range names {
		acc := atObject(accessors, valueInt(attrs[name]))
		count := valueInt(acc["count"])
		if name == "" || count <= 0 || count > limits.MaxPoints || (i > 0 && count != limits.MaxPoints) {
			return nil, fmt.Errorf("%s: invalid accessor or inconsistent vertex count %d", name, count)
		}
		limits.MaxPoints = count
	}
	var indices map[string]any
	if index, ok := prim["indices"]; ok {
		indices = atObject(accessors, valueInt(index))
		count := valueInt(indices["count"])
		ct := valueInt(indices["componentType"])
		if indices["type"] != "SCALAR" || (ct != 5121 && ct != 5123 && ct != 5125) || count < 3 {
			return nil, errors.New("invalid index accessor")
		}
		if mode == 4 {
			if count%3 != 0 || count/3 > limits.MaxFaces {
				return nil, errors.New("invalid index count")
			}
			limits.MaxFaces = count / 3
		}
	}
	mesh, err := draco.Decode(data, limits)
	if err != nil {
		return nil, err
	}
	if mesh.NumPoints != limits.MaxPoints || len(mesh.Faces) == 0 {
		return nil, errors.New("decoded shape disagrees with accessors")
	}
	if indices == nil {
		indices = map[string]any{"componentType": 5125, "type": "SCALAR", "count": len(mesh.Faces)}
	} else if mode == 5 {
		indices = maps.Clone(indices)
		indices["count"] = len(mesh.Faces)
	} else if len(mesh.Faces) != valueInt(indices["count"]) {
		return nil, errors.New("decoded index count disagrees with accessor")
	}
	out := new(dracoOutput)
	for _, name := range names {
		id := valueInt(ids[name])
		attr, ok := mesh.Attribute(uint32(id))
		if id < 0 || !ok {
			return nil, fmt.Errorf("%s: invalid Draco attribute ID %d", name, id)
		}
		acc := atObject(accessors, valueInt(attrs[name]))
		if err := out.write(name, acc, attr, nil, remaining); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	if err := out.write("", indices, draco.Attribute{}, mesh.Faces, remaining); err != nil {
		return nil, fmt.Errorf("indices: %w", err)
	}
	return out, nil
}

// Pack in the accessor's original type. Keep normalized integers in storage
// units so the ordinary glTF attribute path normalizes them exactly once.
func (out *dracoOutput) write(name string, acc map[string]any, attr draco.Attribute, faces []uint32, budget int) error {
	typ, _ := acc["type"].(string)
	n := map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4}[typ]
	ct := valueInt(acc["componentType"])
	width := map[int]int{5120: 1, 5121: 1, 5122: 2, 5123: 2, 5125: 4, 5126: 4}[ct]
	if width == 0 || n == 0 || (faces == nil && (attr.NumComponents() != n || (attr.IsFloat() && ct != 5126))) {
		return fmt.Errorf("incompatible accessor %s/%d", typ, ct)
	}
	stride := n * width
	view := map[string]any{}
	if faces == nil && stride%4 != 0 {
		stride = (stride + 3) &^ 3
		view["byteStride"] = stride
	}
	offset := (len(out.data) + 3) &^ 3
	count := valueInt(acc["count"])
	if count <= 0 || count > (budget-offset)/stride {
		return errors.New("decoded data exceeds memory limit")
	}
	size := count * stride
	out.data = append(out.data, make([]byte, offset+size-len(out.data))...)
	view["byteOffset"], view["byteLength"] = offset, size
	out.parts = append(out.parts, dracoPart{name, maps.Clone(acc), view})
	for p := range count {
		for c := range n {
			var v float64
			if faces != nil {
				v = float64(faces[p])
			} else {
				var err error
				v, err = attr.Value(p, c)
				if err != nil {
					return err
				}
			}
			dst := out.data[offset+p*stride+c*width:]
			switch ct {
			case 5126:
				if math.IsNaN(v) || math.Abs(v) > math.MaxFloat32 {
					return errors.New("invalid float component")
				}
				binary.LittleEndian.PutUint32(dst, math.Float32bits(float32(v)))
			case 5120, 5121:
				if (ct == 5120 && float64(int8(v)) != v) || (ct == 5121 && float64(uint8(v)) != v) {
					return errors.New("component exceeds byte range")
				}
				dst[0] = byte(int64(v))
			case 5122, 5123:
				if (ct == 5122 && float64(int16(v)) != v) || (ct == 5123 && float64(uint16(v)) != v) {
					return errors.New("component exceeds short range")
				}
				binary.LittleEndian.PutUint16(dst, uint16(int64(v)))
			case 5125:
				if float64(uint32(v)) != v {
					return errors.New("component exceeds uint range")
				}
				binary.LittleEndian.PutUint32(dst, uint32(v))
			}
		}
	}
	return nil
}
