// Command junglegpu checks spatial-cell visibility over the extracted camera
// path. Run from src. The reported time includes device creation, transfer,
// dispatch and readback for every chunk. It is not a rendering frame time.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/rendering/scene_visibility"
	"kaijuengine.com/tools/jungle"
)

type report struct {
	SourceSHA256                                 string
	Placements, SpatialLeaves, Poses, Dispatches int
	FirstVisible, PeakVisible                    int
	CheckedMemberships                           uint64
	CheckedVisibleIDs, NonemptyDraws             uint64
	PeakBufferBytes                              int
	OffscreenWallMS                              float64
}

func run(root string, masksOnly bool) (report, error) {
	var result report
	shader, err := os.ReadFile("editor/editor_embedded_content/editor_content/renderer/spv/scene_cells.comp.spv")
	if err != nil {
		return result, err
	}
	s, err := jungle.OpenBenchmark(root)
	if err != nil {
		return result, err
	}
	if err := s.Verify(); err != nil {
		return result, err
	}
	index, err := s.Index()
	if err != nil {
		return result, err
	}
	static, err := index.StaticIndex(s)
	if err != nil {
		return result, err
	}
	cameras := make([]geometry.Frustum, len(s.Camera.Path))
	for i := range cameras {
		cameras[i] = s.Camera.Frustum(i)
	}
	batches, err := static.CellBatches(cameras)
	var scratch []uint32
	if !masksOnly {
		// One geometry range per prototype in a conceptual concatenation of
		// all source index and vertex records. No triangle data is uploaded.
		sections := make([]scene_visibility.DrawGeometry, len(s.Meshes))
		var first, base uint64
		for i, m := range s.Meshes {
			if first+uint64(m.Triangles)*3 > 1<<32-1 || base+uint64(m.Corners) > 1<<31-1 {
				return result, fmt.Errorf("scene cannot fit a single indexed geometry buffer")
			}
			sections[i] = scene_visibility.DrawGeometry{IndexCount: uint32(m.Triangles) * 3, FirstIndex: uint32(first), VertexOffset: int32(base)}
			first += uint64(m.Triangles) * 3
			base += uint64(m.Corners)
		}
		batches, err = static.DrawBatches(cameras, func(p uint32) scene_visibility.DrawGeometry { return sections[p] }, 0)
		scratch = make([]uint32, s.Totals.Instances)
	}
	if err != nil {
		return result, err
	}
	result.SourceSHA256 = s.SourceSHA256
	result.Poses = len(cameras)
	result.Placements = len(static.PlacementIDs())
	visible := make([]int, len(cameras))
	view := static.NewView()
	for b := range batches {
		start := time.Now()
		err := offscreen.Run(shader, b.Words, b.GroupsX, b.GroupsY)
		result.OffscreenWallMS += float64(time.Since(start)) / 1e6
		if err != nil {
			return result, err
		}
		result.SpatialLeaves += len(b.Cells)
		result.Dispatches++
		result.PeakBufferBytes = max(result.PeakBufferBytes, len(b.Words)*4)
		for _, cell := range b.Cells {
			result.CheckedMemberships += uint64(cell.Count) * uint64(len(cameras))
		}
		for i, f := range cameras {
			var count, commands int
			if masksOnly {
				count, err = b.Compare(i, view.Cull(f))
			} else {
				count, commands, err = b.CompareIDs(i, view.Cull(f), static.PlacementIDs(), scratch)
				result.CheckedVisibleIDs += uint64(count)
				result.NonemptyDraws += uint64(commands)
			}
			if err != nil {
				return result, err
			}
			visible[i] += count
		}
	}
	if result.CheckedMemberships != uint64(result.Placements)*uint64(len(cameras)) {
		return result, fmt.Errorf("incomplete GPU coverage: %d membership checks", result.CheckedMemberships)
	}
	result.FirstVisible = visible[0]
	for _, n := range visible {
		result.PeakVisible = max(result.PeakVisible, n)
	}
	return result, nil
}

func main() {
	root := flag.String("scene", os.Getenv("KAIJU_JUNGLE"), "extracted Jungle Ruins dataset directory")
	out := flag.String("out", "", "optional JSON report path")
	masksOnly := flag.Bool("masks-only", false, "check leaf masks only, skipping indirect command and placement ID compaction")
	flag.Parse()
	result, err := run(*root, *masksOnly)
	if err != nil {
		log.Fatal(err)
	}
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	data = append(data, '\n')
	if *out != "" {
		if err = os.WriteFile(*out, data, 0644); err != nil {
			log.Fatal(err)
		}
	}
	if _, err = os.Stdout.Write(data); err != nil {
		log.Fatal(err)
	}
}
