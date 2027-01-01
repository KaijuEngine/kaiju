/******************************************************************************
 * MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)
 ******************************************************************************/

package gltfcodec

import (
	"errors"
	"fmt"
)

const (
	extMeshopt = "EXT_meshopt_compression"
	khrMeshopt = "KHR_meshopt_compression"
	// A v1 stream can represent thousands of identical bytes with a handful
	// of control bytes. Bound the total decoded allocation for an asset.
	maxMeshoptBytes = 512 << 20
)

// DecodeMeshopt materializes compressed buffer views in independent buffers.
// Accessor indices, offsets within the views and unrelated extensions survive.
// Top-level extension lists are maintained by the glTF preprocessing pass.
func DecodeMeshopt(doc map[string]any, buffers *[][]byte) error {
	views, _ := doc["bufferViews"].([]any)
	sources, _ := doc["buffers"].([]any)
	original := *buffers
	budget := maxMeshoptBytes
	for i := range views {
		view := atObject(views, i)
		ext, _ := view["extensions"].(map[string]any)
		_, legacy := ext[extMeshopt]
		_, current := ext[khrMeshopt]
		if !legacy && !current {
			continue
		}
		if legacy && current {
			return fmt.Errorf("bufferView %d declares both meshopt extensions", i)
		}
		key := extMeshopt
		if current {
			key = khrMeshopt
		}
		if len(sources) != len(*buffers) {
			return fmt.Errorf("%s: mismatched buffer table", key)
		}
		data, err := meshoptDecodeView(view, ext[key], original, budget, current)
		if err != nil {
			return fmt.Errorf("%s bufferView %d: %w", key, i, err)
		}
		budget -= len(data)
		view["buffer"], view["byteOffset"] = len(*buffers), 0
		*buffers = append(*buffers, data)
		sources = append(sources, map[string]any{"byteLength": len(data)})
		delete(ext, key)
		if len(ext) == 0 {
			delete(view, "extensions")
		}
	}
	if sources != nil {
		doc["buffers"] = sources
	}
	for _, source := range sources {
		buffer, _ := source.(map[string]any)
		if ext, ok := buffer["extensions"].(map[string]any); ok {
			delete(ext, extMeshopt)
			delete(ext, khrMeshopt)
			if len(ext) == 0 {
				delete(buffer, "extensions")
			}
		}
	}
	return nil
}

func meshoptDecodeView(view map[string]any, raw any, buffers [][]byte, budget int, current bool) ([]byte, error) {
	e, _ := raw.(map[string]any)
	buffer, size := valueInt(e["buffer"]), valueInt(e["byteLength"])
	off := 0
	if val, ok := e["byteOffset"]; ok {
		off = valueInt(val)
	}
	if buffer < 0 || buffer >= len(buffers) {
		return nil, errors.New("invalid compressed buffer")
	}
	src := buffers[buffer]
	if off < 0 || size <= 0 || off > len(src)-size {
		return nil, errors.New("compressed range exceeds buffer")
	}
	n, s := valueInt(e["count"]), valueInt(e["byteStride"])
	if stride, ok := view["byteStride"]; ok && valueInt(stride) != s {
		return nil, errors.New("byteStride differs from buffer view")
	}
	if s <= 0 || n <= 0 || n > budget/s || valueInt(view["byteLength"]) != n*s {
		return nil, errors.New("invalid or excessive decoded byteLength")
	}
	mode, _ := e["mode"].(string)
	filter := "NONE"
	if f, ok := e["filter"]; ok {
		filter, _ = f.(string)
	}
	return decodeMeshoptStream(src[off:off+size], n, s, mode, filter, current)
}

func decodeMeshoptStream(src []byte, n, s int, mode, filter string, current bool) ([]byte, error) {
	switch mode {
	case "ATTRIBUTES":
		if s%4 != 0 || s > 256 {
			return nil, errors.New("invalid attribute stride")
		}
		switch filter {
		case "NONE", "EXPONENTIAL":
		case "OCTAHEDRAL", "COLOR":
			if s != 4 && s != 8 || filter == "COLOR" && !current {
				return nil, fmt.Errorf("unsupported %s filter or stride", filter)
			}
		case "QUATERNION":
			if s != 8 {
				return nil, errors.New("invalid quaternion stride")
			}
		default:
			return nil, fmt.Errorf("unknown filter %q", filter)
		}
		dst, err := meshoptAttributes(src, n, s, current)
		if err == nil && filter != "NONE" {
			err = meshoptFilter(dst, s, filter)
		}
		return dst, err
	case "TRIANGLES", "INDICES":
		if s != 2 && s != 4 || filter != "NONE" {
			return nil, errors.New("invalid index stride or filter")
		}
		if mode == "TRIANGLES" {
			return meshoptTriangles(src, n, s)
		}
		return meshoptIndices(src, n, s)
	default:
		return nil, fmt.Errorf("unknown mode %q", mode)
	}
}

func unzigzag(v uint32) uint32 { return (v >> 1) ^ -(v & 1) }
