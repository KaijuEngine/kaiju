//go:build debug && editor

package integration_testing

import (
	"context"
	"fmt"
	"os"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_embedded_content"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/editor/mesh_terrain/publish"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func init() {
	tests["mesh-terrain-hlod"] = func(host *engine.Host) { testTerrainHLOD(host, false) }
	tests["mesh-terrain-hlod-levels"] = func(host *engine.Host) { testTerrainHLOD(host, true) }
}

// A published proxy must retain the editable source material and its SVT.
// Check actual pixels as well as the residency state of each member.
func testTerrainHLOD(host *engine.Host, multilevel bool) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	root, d, _, mat := streamingTextureFixture()
	validate := func() {
		report, err := d.ValidateProject(context.Background())
		must(err)
		if !report.Valid || report.Materials != 1 || report.EditableMaterials != 1 {
			panic(fmt.Sprintf("HLOD authoring failed %+v", report))
		}
	}
	validate()
	segments, sections := 32, 4
	name := "mesh-terrain-hlod"
	if multilevel {
		segments, sections = 64, 16
		name += "-levels"
	}
	grid, err := mt.Grid(16, 16, segments, segments)
	must(err)
	terrain, err := mt.New("Ridge", grid)
	must(err)
	terrain.Doc.Material = mat
	terrain.Doc.GridSize = 8
	terrain.Doc.HLODCellSize = 20
	terrain.Doc.HLODDistance = 20
	terrain.Doc.HLODEdgeLength = 2
	if multilevel {
		terrain.Doc.GridSize = 4
		terrain.Doc.HLODCellSize = 4
		terrain.Doc.HLODEdgeLength = .45
		terrain.Doc.HLODLevels = []mt.HLODLevel{
			{Distance: 52, CellSize: 8, EdgeLength: .7},
			{Distance: 88, CellSize: 12, EdgeLength: 1.1},
			{Distance: 128, CellSize: 24, EdgeLength: 2},
		}
	}
	result, err := publish.Publish(d, &terrain.Doc)
	must(err)
	var counts [5]int
	counts[0] = sections
	for _, level := range result.HLODAssetLevels {
		counts[level]++
	}
	if len(result.HLODAssets) != len(result.HLODAssetLevels) || len(result.Assets) != sections ||
		(!multilevel && counts[1] != 1) || (multilevel && (counts[1] == 0 || counts[2] == 0 || counts[3] == 0 || counts[4] != 1)) {
		panic(fmt.Sprintf("incorrect proxy group %+v", result))
	}
	must(d.Save())
	id := d.Stage.Id
	d.Close()
	d, err = authoring.Open(root, id)
	must(err)
	validate()
	content := host.AssetDatabase().(*editor_embedded_content.EditorContent)
	content.Pfs = d.Files
	content.SetProjectContentIndex(d.Cache.List())
	eyes := [...]matrix.Vec3{{0, 11, 10}, {0, 30, 28}, {0, 54, 50}, {0, 83, 79}, {0, 122, 118}}
	route := []int{0, 1, 0}
	if multilevel {
		route = []int{0, 1, 2, 3, 4, 3, 2, 1, 0}
	}
	look := func(v matrix.Vec3) { host.PrimaryCamera().SetPositionAndLookAt(v, matrix.Vec3Zero()) }
	look(eyes[0])
	loaded := d.Stage.Load(host)
	if len(loaded.Roots) != 1 || len(loaded.Roots[0].Children) != sections {
		panic("lost editable detail sections")
	}
	parts := loaded.Roots[0].Children
	must(os.MkdirAll(".cache", 0755))
	var previous [5]int
	var step func(int)
	step = func(i int) {
		level := route[i]
		look(eyes[level])
		host.RunAfterFrames(30, func() {
			var visible [5]int
			for _, part := range parts {
				if sd := part.ShaderData(); sd != nil && sd.IsInView() {
					visible[0]++
				}
				for tier := 1; tier < len(visible); tier++ {
					for _, p := range part.NamedData(stages.HLODProxyLevelKey(tier)) {
						if p.(rendering.DrawInstance).IsInView() {
							visible[tier]++
						}
					}
				}
			}
			frame, err := captureScreenshotImage(host)
			must(err)
			must(writeScreenshotImage(frame, fmt.Sprintf(".cache/%s-%d.png", name, i)))
			pixels := 0
			for y := range frame.Bounds().Dy() {
				for x := range frame.Bounds().Dx() {
					c := frame.RGBAAt(x, y)
					if c.B < 32 && (c.R > 80 || c.G > 80) {
						pixels++
					}
				}
			}
			fmt.Printf("HLOD level %d, visible draws %v, surface pixels %d\n", level, visible, pixels)
			var want [5]int
			want[level] = counts[level]
			if pixels < 500 || visible != want {
				panic(fmt.Sprintf("inconsistent HLOD frame, expected %v", want))
			}
			if first := previous[level]; first != 0 && (pixels < first*99/100 || pixels > first*101/100) {
				panic("coverage changed after HLOD return")
			}
			previous[level] = pixels
			if i+1 < len(route) {
				step(i + 1)
				return
			}
			d.Close()
			must(os.RemoveAll(root))
			fmt.Println(name, "passed")
			os.Exit(0)
		})
	}
	step(0)
}
