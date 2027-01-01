/******************************************************************************
 * MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)
 ******************************************************************************/

package gltfcodec

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"testing"
)

// Independent vectors produced with meshoptimizer 1.3.0's encodeGltfBuffer
// and checked with its WebAssembly decodeGltfBuffer. meshopt.gltf uses the
// first two streams, with a URI-less fallback and a nonzero index offset.
var meshoptVectors = []struct {
	mode, filter string
	stride       int
	stream, want string
}{
	{"ATTRIBUTES", "NONE", 12, "a000000133000000ffff01330000007e7d0000010c000000ff010c0000007e000000000000000000000000000000000000000000000000000000000000000000000000", "0000000000000000000000000000803f00000000000000000000803f0000803f00000000000000000000803f00000000"},
	{"TRIANGLES", "NONE", 2, "e1f000007687566778a9866589689801690000", "000001000200000002000300"},
	{"TRIANGLES", "NONE", 4, "e1f01013fe2363ff1ed704ffa08d069f8806aa03007687566778a9866589689801690000", "00000000010000000200000002000000010000000300000003000000010000000000000004000000050000000000000005000000040000000200000000000000010000000200000050c300004001000015020000150200004001000016020000000000000100000002000000"},
	{"INDICES", "NONE", 4, "d10081d46108051404e7b461988ac6170200000000", "00000000801a060002000000811a06000700000008000000e70300004e61bc004d61bc00"},
	{"INDICES", "NONE", 2, "d104f1fe0f091c00000000", "0100dcffdeff0800"},
	{"ATTRIBUTES", "OCTAHEDRAL", 4, "a0013c0000003685013c00000048a100013c00000004fe0000000000000000000000000000000000000000000000000000000000003f7f", "00007f7f4c660081c1b0b400"},
	{"ATTRIBUTES", "COLOR", 4, "a1ff0034002c0094003b000000000000000000000000000000000000003dfadd6600", "b534cd9981fd4020"},
	{"ATTRIBUTES", "OCTAHEDRAL", 8, "a0013c000000dac8013c0000003687013c000000db96013c00000048a50000013400000004012c000000ff00000000000000000000000000000000000000000000000000000000ff3fff7f", "00000000ff7fff7fcb4c66660000018090c215ae34b30000"},
	{"ATTRIBUTES", "COLOR", 8, "a1ffff0064003600cc002e0064009600cb003b0000000000000000000000000000cd3c9af9cddc66660000", "35b33433cdcc99990080fdff00400020"},
	{"ATTRIBUTES", "QUATERNION", 8, "a0010c0000002c010c0000000f010c000000420108000000013c0000006db0013c0000000c0901340000000300000000000000000000000000000000000000000000000000000000000000ff07", "000000000000ff7fcd4c6566000000009f596ca6c70cc70c"},
	{"ATTRIBUTES", "EXPONENTIAL", 12, "a00001300000001700011000000000013000000047000110000000000130000000ff012000000001100000000000000000000000000000000000000000000000001400f4003800f400c0fff4", "0000a03f00006040000080c00000803e0000203f00000040"},
}

func TestMeshoptStreams(t *testing.T) {
	for _, v := range meshoptVectors {
		t.Run(fmt.Sprintf("%s_%s_%d", v.mode, v.filter, v.stride), func(t *testing.T) {
			src, err := hex.DecodeString(v.stream)
			if err != nil {
				t.Fatal(err)
			}
			want, err := hex.DecodeString(v.want)
			if err != nil {
				t.Fatal(err)
			}
			count := len(want) / v.stride
			current := src[0] == 0xa1
			got, err := decodeMeshoptStream(src, count, v.stride, v.mode, v.filter, current)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("decode returned %x (%v), want %x", got, err, want)
			}
			for i := range src {
				if _, err := decodeMeshoptStream(src[:i], count, v.stride, v.mode, v.filter, current); err == nil {
					t.Fatalf("accepted truncated stream at byte %d", i)
				}
			}
		})
	}
}

func TestMeshoptV1ChannelPredictors(t *testing.T) {
	// encodeVertexBufferLevel(data, 257, 8, 3, 1) uses 16-bit deltas
	// and rotated XOR in the same block, then a single trailing vertex.
	src, err := hex.DecodeString("a12828060000002aaaaaaa010002060000002aaaaaaa0100020600000004c4c4c403070301000f05000000feff818381878183818f8183818781838101009febea0202810000000000000000000000000000fe000000000000000152")
	if err != nil {
		t.Fatal(err)
	}
	got, err := meshoptAttributes(src, 257, 8, true)
	if err != nil {
		t.Fatal(err)
	}
	for j := range 257 {
		i := uint32(min(j, 16) + j/256)
		p := got[j*8:]
		if binary.LittleEndian.Uint16(p) != uint16(254+i) || binary.LittleEndian.Uint16(p[2:]) != uint16(256*i) ||
			binary.LittleEndian.Uint32(p[4:]) != (i<<19^i<<26) {
			t.Fatalf("wrong predictors at vertex %d: %x", j, p[:8])
		}
	}
	if _, err = meshoptAttributes(src, 257, 8, false); err == nil {
		t.Fatal("EXT accepted a KHR-only v1 stream")
	}
}

func TestMeshoptMetadata(t *testing.T) {
	src, _ := hex.DecodeString(meshoptVectors[1].stream)
	buffers := [][]byte{src, nil}
	for _, tc := range []struct {
		key   string
		value any
	}{
		{"buffer", 1}, {"buffer", -1}, {"byteOffset", -1}, {"byteOffset", 1}, {"count", 0}, {"count", 1 << 30}, {"count", 1.5}, {"count", 5}, {"byteStride", 3}, {"byteLength", len(src) + 1}, {"filter", "OCTAHEDRAL"}, {"filter", 0}, {"mode", "EXTENDED"},
	} {
		e := map[string]any{"buffer": 0, "byteLength": len(src), "count": 6, "byteStride": 2, "mode": "TRIANGLES"}
		e[tc.key] = tc.value
		view := map[string]any{"byteLength": 12}
		if _, err := meshoptDecodeView(view, e, buffers, maxMeshoptBytes, false); err == nil {
			t.Errorf("accepted invalid %s=%v", tc.key, tc.value)
		}
	}
	for _, key := range []string{extMeshopt, khrMeshopt} {
		e := map[string]any{"buffer": 0, "byteLength": len(src), "count": 6, "byteStride": 2, "mode": "TRIANGLES"}
		ext := map[string]any{key: e, "other": true}
		view := map[string]any{"buffer": 1, "byteOffset": 8, "byteLength": 12, "extensions": ext}
		doc := map[string]any{"buffers": []any{map[string]any{"byteLength": len(src)}, map[string]any{"byteLength": 20}}, "bufferViews": []any{view}}
		data := buffers
		if err := DecodeMeshopt(doc, &data); err != nil {
			t.Fatal(err)
		}
		if view["buffer"] != 2 || view["byteOffset"] != 0 || len(data) != 3 || len(data[2]) != 12 || ext[key] != nil || ext["other"] != true {
			t.Fatalf("invalid decoded view: %v", view)
		}
	}
}

func FuzzMeshoptStreams(f *testing.F) {
	for i, v := range meshoptVectors {
		src, _ := hex.DecodeString(v.stream)
		f.Add(i, src)
	}
	f.Fuzz(func(t *testing.T, index int, src []byte) {
		v := meshoptVectors[uint(index)%uint(len(meshoptVectors))]
		_, _ = decodeMeshoptStream(src, len(v.want)/2/v.stride, v.stride, v.mode, v.filter, true)
	})
}
