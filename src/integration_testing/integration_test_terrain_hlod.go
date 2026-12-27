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

func init() { tests["mesh-terrain-hlod"] = testTerrainHLOD }

// A published proxy must retain the editable source material and its SVT.
// Check actual pixels as well as the residency state of each member.
func testTerrainHLOD(host *engine.Host) {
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
	grid, err := mt.Grid(16, 16, 32, 32)
	must(err)
	terrain, err := mt.New("Ridge", grid)
	must(err)
	terrain.Doc.Material = mat
	terrain.Doc.GridSize = 8
	terrain.Doc.HLODCellSize = 20
	terrain.Doc.HLODDistance = 20
	terrain.Doc.HLODEdgeLength = 2
	result, err := publish.Publish(d, &terrain.Doc)
	must(err)
	if len(result.HLODAssets) != 1 || len(result.Assets) != 4 {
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
	near := matrix.Vec3{0, 11, 10}
	far := matrix.Vec3{0, 34, 32}
	look := func(v matrix.Vec3) { host.PrimaryCamera().SetPositionAndLookAt(v, matrix.Vec3Zero()) }
	look(near)
	loaded := d.Stage.Load(host)
	if len(loaded.Roots) != 1 || len(loaded.Roots[0].Children) != 4 {
		panic("expected four editable detail sections")
	}
	parts := loaded.Roots[0].Children
	must(os.MkdirAll(".cache", 0755))
	var first int
	var step func(int)
	step = func(i int) {
		distant := i == 1
		if distant {
			look(far)
		} else {
			look(near)
		}
		host.RunAfterFrames(30, func() {
			details, proxies := 0, 0
			for _, part := range parts {
				if sd := part.ShaderData(); sd != nil && sd.IsInView() {
					details++
				}
				for _, p := range part.NamedData(stages.HLODProxyKey) {
					if p.(rendering.DrawInstance).IsInView() {
						proxies++
					}
				}
			}
			frame, err := captureScreenshotImage(host)
			must(err)
			must(writeScreenshotImage(frame, fmt.Sprintf(".cache/hlod-%d.png", i)))
			pixels := 0
			for y := range frame.Bounds().Dy() {
				for x := range frame.Bounds().Dx() {
					c := frame.RGBAAt(x, y)
					if c.B < 32 && (c.R > 80 || c.G > 80) {
						pixels++
					}
				}
			}
			fmt.Printf("HLOD camera %d, detail %d, proxy %d, surface pixels %d\n", i, details, proxies, pixels)
			if pixels < 500 || (distant && (details != 0 || proxies != 1)) || (!distant && (details != 4 || proxies != 0)) {
				panic("inconsistent HLOD frame")
			}
			if i == 0 {
				first = pixels
			}
			if i < 2 {
				step(i + 1)
				return
			}
			if pixels < first*99/100 || pixels > first*101/100 {
				panic("detail coverage changed after HLOD return")
			}
			d.Close()
			must(os.RemoveAll(root))
			fmt.Println("mesh-terrain-hlod passed")
			os.Exit(0)
		})
	}
	step(0)
}
