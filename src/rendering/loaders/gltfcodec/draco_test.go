// Copyright (c) 2015-present Brent Farris. MIT License.
package gltfcodec

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"
)

// Reference streams generated with Google's draco3d 1.5.7. Two triangles
// on the unit square, normals +Z, and RGBA = (x,y,0,1) normalized bytes.
// Draco IDs are COLOR_0=0, POSITION=1, NORMAL=2, deliberately different
// from the accessor indices. Position and normal quantization: 14 / 10 bits.
const (
	dracoSequential  = "RFJBQ08CAgEAAAACBAEAAQICAwABAwICBAEAAAkDAAEBCQMAAgECAwABAQADAwEwARADADSCGCIAAAAAAP8AAAAAAQEAAwMBMAEQAwA0gogEAAAAAP8/AAAAAwEACgMBMBsBEAMAHIIA/gP/AwAA/wEAAAAAAAAAAAAAAAAAAAAAgD8OCg=="
	dracoEdgebreaker = "RFJBQ08CAgEBAAAABAICAgAAAR//ARH/ARH/AREDAAAA/wAAAQAAAQICBAEAAQEACQMAAQIBAQkDAAIDAQEBAAMDATABEAMAKII4AgAAAAAA/wAAAAEBAQADAwEwARADACiCmAAAAAAA/z8AAAAAAAAAAAAAAAAAAAAAgD8OAAMBAAoDATAbARADAByCAP4D/wMAAP8BAAAK"
)

func dracoFixture(t testing.TB, stream string) (map[string]any, map[string]any, [][]byte) {
	t.Helper()
	payload, err := base64.StdEncoding.DecodeString(stream)
	if err != nil {
		t.Fatal(err)
	}
	prim := map[string]any{
		"attributes": map[string]any{"POSITION": 0, "COLOR_0": 2, "NORMAL": 1, "_EXTRA": 4},
		"indices":    3,
		"extensions": map[string]any{dracoExtension: map[string]any{"bufferView": 0, "attributes": map[string]any{"POSITION": 1, "COLOR_0": 0, "NORMAL": 2}}},
	}
	doc := map[string]any{
		"buffers":     []any{map[string]any{"byteLength": len(payload) + 4}},
		"bufferViews": []any{map[string]any{"buffer": json.Number("0"), "byteOffset": 4, "byteLength": len(payload)}},
		"accessors": []any{
			map[string]any{"count": 4, "type": "VEC3", "componentType": 5126, "byteOffset": 12, "bufferView": 0},
			map[string]any{"count": 4, "type": "VEC3", "componentType": 5126},
			map[string]any{"count": 4, "type": "VEC4", "componentType": 5121, "normalized": true},
			map[string]any{"count": 6, "type": "SCALAR", "componentType": 5123},
			map[string]any{"count": 4, "type": "SCALAR", "componentType": 5126},
		},
		"meshes": []any{map[string]any{"primitives": []any{prim}}},
	}
	return doc, prim, [][]byte{append(make([]byte, 4), payload...)}
}

func TestDracoReferenceStreams(t *testing.T) {
	for _, stream := range []string{dracoSequential, dracoEdgebreaker} {
		doc, prim, buffers := dracoFixture(t, stream)
		if stream == dracoEdgebreaker {
			prim["mode"] = 5
		}
		if err := DecodeDraco(doc, &buffers); err != nil {
			t.Fatal(err)
		}
		attrs := prim["attributes"].(map[string]any)
		if len(buffers) != 2 || prim["mode"] != 4 || prim["extensions"] != nil || attrs["_EXTRA"] != 4 {
			t.Fatalf("bad primitive: %v", prim)
		}
		read := func(id any) []byte {
			acc := atObject(doc["accessors"].([]any), valueInt(id))
			if acc["byteOffset"] != nil {
				t.Fatal("kept fallback offset")
			}
			view := atObject(doc["bufferViews"].([]any), valueInt(acc["bufferView"]))
			off := valueInt(view["byteOffset"])
			return buffers[valueInt(view["buffer"])][off : off+valueInt(view["byteLength"])]
		}
		pos, norm, col, idx := read(attrs["POSITION"]), read(attrs["NORMAL"]), read(attrs["COLOR_0"]), read(prim["indices"])
		f := func(data []byte, i int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(data[i*4:])) }
		seen := map[[2]float32]bool{}
		for i := range 4 {
			x, y := f(pos, i*3), f(pos, i*3+1)
			seen[[2]float32{x, y}] = true
			if (x != 0 && x != 1) || (y != 0 && y != 1) || f(pos, i*3+2) != 0 || f(norm, i*3+2) < .999 ||
				col[4*i] != byte(255*x) || col[4*i+1] != byte(255*y) || col[4*i+2] != 0 || col[4*i+3] != 255 {
				t.Fatalf("point %d mismatched attributes: %v,%v, %v", i, x, y, col)
			}
		}
		if len(seen) != 4 || len(idx) != 12 {
			t.Fatal("lost vertices or triangles")
		}
		for i := 0; i < 6; i += 3 {
			a, b, c := int(binary.LittleEndian.Uint16(idx[2*i:]))*3, int(binary.LittleEndian.Uint16(idx[2*i+2:]))*3, int(binary.LittleEndian.Uint16(idx[2*i+4:]))*3
			area := (f(pos, b)-f(pos, a))*(f(pos, c+1)-f(pos, a+1)) - (f(pos, b+1)-f(pos, a+1))*(f(pos, c)-f(pos, a))
			if area != 1 {
				t.Fatalf("bad winding or indices: %v", idx)
			}
		}
	}
}

func BenchmarkDracoDecodePrimitive(b *testing.B) {
	doc, prim, buffers := dracoFixture(b, dracoEdgebreaker)
	ext := prim["extensions"].(map[string]any)[dracoExtension].(map[string]any)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := decodeDracoPrimitive(buffers[0][4:], doc["accessors"].([]any), prim, ext, 512<<20); err != nil {
			b.Fatal(err)
		}
	}
}

func TestDracoValidation(t *testing.T) {
	for _, bad := range []string{"mode", "range", "count", "type", "stream", "id", "index count", "index type", "vertex limit"} {
		t.Run(bad, func(t *testing.T) {
			doc, p, buffers := dracoFixture(t, dracoEdgebreaker)
			acc := doc["accessors"].([]any)
			switch bad {
			case "mode":
				p["mode"] = 6
			case "range":
				atObject(doc["bufferViews"].([]any), 0)["byteOffset"] = -1
			case "count":
				atObject(acc, 1)["count"] = 3
			case "type":
				atObject(acc, 0)["type"] = "VEC2"
			case "stream":
				atObject(doc["bufferViews"].([]any), 0)["byteLength"] = 30
			case "id":
				p["extensions"].(map[string]any)[dracoExtension].(map[string]any)["attributes"].(map[string]any)["POSITION"] = 8
			case "index count":
				atObject(acc, 3)["count"] = 9
			case "index type":
				atObject(acc, 3)["componentType"] = 5120
			case "vertex limit":
				for i := range 3 {
					atObject(acc, i)["count"] = math.MaxInt32
				}
			}
			if err := DecodeDraco(doc, &buffers); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
