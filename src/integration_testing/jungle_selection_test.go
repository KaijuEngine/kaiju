//go:build debug && editor

package integration_testing

import (
	"os"
	"reflect"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/concurrent"
	"kaijuengine.com/rendering"
	"kaijuengine.com/tools/jungle"
)

// Use the production placement order and paged bands without creating GPU resources.
func selectionWalk(t testing.TB, meshes []jungle.Mesh, models [][]matrix.Mat4) *jungleWalk {
	t.Helper()
	w := &jungleWalk{scene: &jungleSceneReport{StagedPlacements: 3}, grassShadows: true}
	w.initScene(meshes, models)
	threads := new(concurrent.Threads)
	threads.Initialize()
	threads.Start()
	t.Cleanup(threads.Stop)
	mesh := rendering.NewMesh("test", nil, nil)
	for id := range w.prototypes {
		if len(w.prototypes[id].fields) == 0 {
			continue
		}
		if err := w.buildBands(id, mesh); err != nil {
			t.Fatal(err)
		}
	}
	w.index.RetainVisibilityOnly()
	w.selection.init(threads, w.prototypes)
	return w
}

func TestJungleParallelSelection(t *testing.T) {
	c := jungle.Camera{Width: 1280, Height: 720, Near: .1, Far: 300, VerticalFOV: 52}
	meshes := make([]jungle.Mesh, 37)
	models := make([][]matrix.Mat4, len(meshes))
	for i := 1; i < len(meshes); i++ {
		n := 2 + i*i
		meshes[i] = jungle.Mesh{Low: matrix.Vec3{-1, -1, -1}, High: matrix.Vec3One(), Triangles: 2000, Placements: n}
		if i%2 == 0 {
			meshes[i].Name = "Grass_A_01"
			meshes[i].Sections = []jungle.Section{{Triangles: 2000}}
		}
		models[i] = make([]matrix.Mat4, n)
		for j := range models[i] {
			m := matrix.Mat4Identity()
			m[12], m[14] = matrix.Float(j%31*3+i*9), matrix.Float(j/31*9)
			models[i][j] = m
		}
	}
	w := selectionWalk(t, meshes, models)
	serial := selectionWalk(t, meshes, models)
	source := jungle.NewResidencyIndex(meshes, models)
	blocks := make([][]jungle.PlacementBlock, len(meshes))
	for i := range meshes {
		if len(serial.prototypes[i].fields) > 0 {
			_, blocks[i] = source.PlacementBlocks(i, junglePlacementPageSize)
		}
	}
	eyes := []matrix.Vec3{{}, {311, 30, 260}, {-3000, 1, -600}, {0, 100, 15}}
	for _, eye := range eyes {
		w.restage(c, eye)
		window := c.Residency(eye, 8, 192)
		expected := serial.scene.StagedPlacements
		for i := range serial.prototypes {
			// Reference the original blocks, including their short tail.
			// Compare all band state, including spans and version counters.
			fields := serial.prototypes[i].fields
			for _, f := range fields {
				f.band.ResetPages()
			}
			first := 0
			for _, block := range blocks[i] {
				camera, shadow := block.DetailMasks(window, serial.prototypes[i].shadowScale())
				if camera|shadow != 0 {
					expected += len(block.Models)
				}
				for j := range fields {
					if camera&(1<<j) != 0 {
						fields[j].band.IncludePages(first, len(block.Models), shadow&(1<<j) != 0)
					} else if shadow&(1<<j) != 0 {
						fields[j].band.IncludeShadowPages(first, len(block.Models))
					}
				}
				first += len(block.Models)
			}
			for _, f := range fields {
				f.band.PrepareShadowPages()
			}
			if !reflect.DeepEqual(fields, w.prototypes[i].fields) {
				t.Fatalf("bands differ from serial selection at eye %v prototype %d", eye, i)
			}
		}
		if w.staged != expected || w.window != window {
			t.Fatalf("staged %d at %v, expected %d", w.staged, eye, expected)
		}
	}
	if n := testing.AllocsPerRun(1, func() {
		for range 20 {
			for _, eye := range eyes {
				w.restage(c, eye)
			}
		}
	}); n != 0 {
		t.Fatalf("warmed selection allocated %g times", n)
	}
}

func TestJungleStemShadowBands(t *testing.T) {
	root := os.Getenv("KAIJU_JUNGLE")
	if root == "" {
		t.Skip("set KAIJU_JUNGLE to the Blender export")
	}
	s, err := jungle.OpenBenchmark(root)
	if err != nil {
		t.Fatal(err)
	}
	var proxies, vertices, before, after int
	for id, m := range s.Meshes {
		if m.Placements <= 1 || m.Triangles == 0 {
			continue
		}
		for _, part := range cookJungleBands(s, id) {
			if len(part.shadowIndices) == 0 {
				continue
			}
			mat := s.Materials[m.Sections[part.section].Material]
			if mat.AlphaLinked || len(part.indices) < 3*96 || len(part.shadowIndices)*10 > len(part.indices)*9 {
				t.Fatalf("unexpected shadow replacement for %s %s at %g px", m.Name, mat.Name, part.tier.MinPixels)
			}
			// The original placement bounds must still enclose the proxy.
			for _, v := range part.shadowVertices {
				for axis, x := range v.Position {
					if x < m.Low[axis] || x > m.High[axis] {
						t.Fatalf("%s proxy escaped placement bounds", m.Name)
					}
				}
			}
			proxies++
			vertices += len(part.shadowVertices)
			before += len(part.indices) / 3
			after += len(part.shadowIndices) / 3
		}
	}
	if proxies == 0 {
		t.Fatal("no stem detail bands simplified")
	}
	t.Logf("%d shadow meshes, %d vertices, %d -> %d triangles", proxies, vertices, before, after)
}

func BenchmarkJungleRestage(b *testing.B) {
	root := os.Getenv("KAIJU_JUNGLE")
	if root == "" {
		b.Skip("set KAIJU_JUNGLE to the Blender export")
	}
	s, err := jungle.OpenBenchmark(root)
	if err != nil {
		b.Fatal(err)
	}
	models, err := s.AllModels()
	if err != nil {
		b.Fatal(err)
	}
	w := selectionWalk(b, s.Meshes, models)
	c, _ := s.Camera.Traversal()
	c.Width, c.Height = 1280, 720
	var cuts []matrix.Vec3
	for _, pose := range c.Path {
		if len(cuts) == 0 || !w.window.Contains(pose.Eye) {
			w.restage(c, pose.Eye)
			cuts = append(cuts, pose.Eye)
		}
	}
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		w.restage(c, cuts[i])
		i = (i + 1) % len(cuts)
	}
}
