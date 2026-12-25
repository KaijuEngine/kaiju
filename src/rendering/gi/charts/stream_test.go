// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
)

func streamQuad(z matrix.Float) Placement {
	return Placement{
		Positions: []matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {1, 1, 0}, {0, 1, z}, {9, 9, 9}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
}

// Simulate indexed shader loads after the draw list is culled and sorted.
func checkStream(t *testing.T, s Stream, objects []Placement, ids []uint32, l Layout, visible []int) {
	t.Helper()
	faceStart := make([]int, len(objects))
	faces, offset := 0, 0
	for i, m := range objects {
		if s.Bases[i] != uint32(offset) {
			t.Fatalf("base[%d] = %d, want %d", i, s.Bases[i], offset)
		}
		faceStart[i] = faces
		faces += len(m.Indices) / 3
		offset += 4 * len(s.Meshes[ids[i]].Sources)
	}
	if offset != len(s.Words) {
		t.Fatalf("got %d words, want %d", len(s.Words), offset)
	}
	for _, i := range visible {
		m, r := objects[i], s.Meshes[ids[i]]
		if len(r.Indices) != len(m.Indices) {
			t.Fatal("changed index count", i)
		}
		for j, v := range r.Indices {
			src := r.Sources[v]
			if src != m.Indices[j] {
				t.Fatal("changed source", i, j)
			}
			c := l.Charts[l.FaceChart[faceStart[i]+j/3]]
			lo, hi := c.Bounds()
			coord := c.Texel(m.Positions[src])
			dst := s.Bases[i] + 4*v
			words := s.Words[dst : dst+4]
			a, b := UnpackBounds([2]uint32{words[2], words[3]})
			if a != lo || b != hi {
				t.Fatal("wrong flat bounds", i, j, a, b, lo, hi)
			}
			for k := range coord {
				if math.Float32frombits(words[k]) != float32(min(coord[k], hi[k])) {
					t.Fatal("wrong texel", i, j, k)
				}
			}
		}
	}
}

func TestPrepareSharedMesh(t *testing.T) {
	triangle := streamQuad(0)
	triangle.Indices = triangle.Indices[:3]
	triangle.Positions = triangle.Positions[:3]
	parts := []Placement{streamQuad(0), triangle, streamQuad(2)}
	ids := []uint32{math.MaxUint32, 0, math.MaxUint32}
	l, err := BuildCompact(parts, 32, 16, 2)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Prepare(parts, ids, l, 32, 16)
	if err != nil {
		t.Fatal(err)
	}
	// Only the last placement has a seam. Both share the split indices.
	r := s.Meshes[ids[0]]
	if len(s.Meshes) != 2 || !slices.Equal(r.Indices, []uint32{0, 1, 2, 5, 6, 3}) ||
		!slices.Equal(r.Sources, []uint32{0, 1, 2, 3, 4, 0, 2}) {
		t.Fatal(s.Meshes)
	}
	checkStream(t, s, parts, ids, l, []int{2, 0})
	checkStream(t, s, parts, ids, l, []int{1})
	for _, i := range []int{0, 2} {
		unused := s.Bases[i] + 4*4
		if [4]uint32(s.Words[unused:unused+4]) != [4]uint32{} {
			t.Fatal("unused vertex was assigned a chart")
		}
	}
	want := 15*int(unsafe.Sizeof(Address{})) + 4*len(l.Charts) + 2*32 +
		3*4 + 2*int(unsafe.Sizeof([]uint32{})) + (6+3)*4
	if s.ScratchBytes != want {
		t.Fatalf("scratch %d, want %d", s.ScratchBytes, want)
	}
}

func TestPrepareInvalid(t *testing.T) {
	reject := func(parts []Placement, ids []uint32) {
		t.Helper()
		l, err := BuildCompact(parts, 32, 16, 2)
		if err != nil {
			t.Fatal(err)
		}
		s, err := Prepare(parts, ids, l, 32, 16)
		if err == nil || s.Meshes != nil || s.Bases != nil || s.Words != nil {
			t.Fatal("published invalid stream")
		}
	}
	reject([]Placement{streamQuad(0)}, nil)
	m := streamQuad(0)
	m.Indices = []uint32{1, 2, 0, 0, 2, 3}
	reject([]Placement{streamQuad(0), m}, []uint32{1, 1})
	m = streamQuad(0)
	m.Positions = m.Positions[:4]
	reject([]Placement{streamQuad(0), m}, []uint32{1, 1})
}

func TestPreparePlacedVertexCap(t *testing.T) {
	parts := []Placement{streamQuad(0), streamQuad(2)}
	ids := []uint32{1, 1}
	l, err := BuildCompact(parts, 32, 16, 2)
	if err != nil {
		t.Fatal(err)
	}
	for i, m := range parts {
		p := make([]matrix.Vec3, maxStreamVertices/2)
		copy(p, m.Positions)
		parts[i].Positions = p[:len(p)-2]
	}
	s, err := Prepare(parts, ids, l, 32, 16)
	if err != nil || len(s.Words) != 4*maxStreamVertices {
		t.Fatal(len(s.Words), err)
	}
	for i, m := range parts {
		parts[i].Positions = m.Positions[:len(m.Positions)+1]
	}
	if s, err = Prepare(parts, ids, l, 32, 16); err == nil || s.Words != nil {
		t.Fatal("accepted excess placed vertices")
	}
}

func TestSavedStreams(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" {
		t.Skip("set KAIJU_GI_CHART_INPUT to the fixture directory")
	}
	for _, name := range []string{"ceramic", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(dir, name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var scene struct {
				Objects []struct {
					Placement
					Translation matrix.Vec3
				}
			}
			if err = json.Unmarshal(data, &scene); err != nil {
				t.Fatal(err)
			}
			// Compare untranslated geometry. Never infer sharing merely
			// from matching counts or from an object's display name.
			parts := make([]Placement, len(scene.Objects))
			ids := make([]uint32, len(parts))
			visible := make([]int, len(parts))
			original, placed := 0, 0
			for i, m := range scene.Objects {
				ids[i] = uint32(i)
				for j, prior := range scene.Objects[:i] {
					if slices.Equal(prior.Indices, m.Indices) && slices.Equal(prior.Positions, m.Positions) {
						ids[i] = ids[j]
						break
					}
				}
				if ids[i] == uint32(i) {
					original += len(m.Positions)
				}
				placed += len(m.Positions)
				parts[i] = Placement{make([]matrix.Vec3, len(m.Positions)), m.Indices}
				for j, p := range m.Positions {
					parts[i].Positions[j] = p.Add(m.Translation)
				}
				visible[i] = len(parts) - 1 - i
			}
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			s, err := Prepare(parts, ids, l, 512, 256)
			if err != nil {
				t.Fatal(err)
			}
			checkStream(t, s, parts, ids, l, visible)
			vertices, indices := 0, 0
			for _, r := range s.Meshes {
				vertices += len(r.Sources)
				indices += len(r.Indices)
			}
			t.Logf("%d placements, %d meshes, unique vertices %d -> %d (+%d), placed %d -> %d",
				len(parts), len(s.Meshes), original, vertices, vertices-original, placed, len(s.Words)/4)
			total := 4 * (indices + vertices + len(s.Bases) + len(s.Words))
			t.Logf("table bytes %d: indices %d, sources %d, bases %d, address words %d",
				total, 4*indices, 4*vertices, 4*len(s.Bases), 4*len(s.Words))
			t.Logf("scratch %d (corners %d), total slice bytes %d",
				s.ScratchBytes, 3*len(l.FaceChart)*int(unsafe.Sizeof(Address{})), total+s.ScratchBytes)
			m := s.Memory(parts, ids, l, 512, 256)
			if m.Stream != total || m.DistinctEdges < m.Components || m.Remapping > s.ScratchBytes {
				t.Fatal("inconsistent chart memory estimate", m)
			}
			t.Logf("CPU bytes %+v, prepared estimate %d, construction peak estimate %d", m, m.PreparedEstimate(), m.PeakEstimate())
		})
	}
}
