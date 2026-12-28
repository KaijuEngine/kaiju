//go:build debug && editor

package integration_testing

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"time"

	"kaijuengine.com/editor"
	"kaijuengine.com/engine"
)

func init() { tests["mesh-terrain-inspection"] = integrationMeshTerrainInspection }

// Exercise inspector automation through the live editor, including rendering
// a saved UV set, index labels, transform controls and a lattice cage.
func integrationMeshTerrainInspection(host *engine.Host) {
	root := automationEditorFixture()
	_, _, h, cleanup, err := editor.IntegrationMeshTerrain(host, root)
	if err != nil {
		panic(err)
	}
	host.RunAfterFrames(7, func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			execute := func(script string) {
				req, err := json.Marshal(map[string]any{"script": "local t=kaiju.terrain\n" + script})
				if err != nil {
					panic(err)
				}
				if _, err := h(ctx, "execute", req); err != nil {
					panic(err)
				}
			}
			capture := func(name string) []byte {
				result, err := h(ctx, "capture", json.RawMessage(`{"target":"terrain","settle":6}`))
				if err != nil {
					panic(err)
				}
				img, err := png.Decode(bytes.NewReader(result.PNG))
				if err != nil {
					panic(err)
				}
				colors := map[[3]uint32]bool{}
				// The checker must contain broad, uniform light squares.
				// A zero UV extent can instead sample noise at cell borders.
				light, stable := 0, 0
				amber := 0
				for y := 0; y < img.Bounds().Dy(); y += 3 {
					for x := 0; x < img.Bounds().Dx(); x += 3 {
						r, g, b, _ := img.At(x, y).RGBA()
						colors[[3]uint32{r, g, b}] = true
						if r > g && g > b+4500 && r > 26000 {
							amber++
						}
						if r > 36000 && g > 36000 && b > 36000 && x+2 < img.Bounds().Dx() {
							light++
							a, _, _, _ := img.At(x+2, y).RGBA()
							if a > 36000 {
								stable++
							}
						}
					}
				}
				if err := os.WriteFile("integration_test_mesh_terrain_"+name+".png", result.PNG, 0600); err != nil {
					panic(err)
				}
				if len(colors) < 4 {
					panic("blank terrain inspector")
				}
				if name == "inspection" && (light < 100 || stable*100 < light*65) {
					panic(fmt.Sprintf("checkerboard is missing or noisy, %d stable of %d light samples", stable, light))
				}
				if name == "lattice" && amber < 40 {
					panic(fmt.Sprintf("lattice cage missing, %d amber samples", amber))
				}
				fmt.Println(name, img.Bounds(), len(colors), "sampled colors")
				return result.PNG
			}
			execute(`
local d=t.current()
d=t.patch{revision=d.revision, edits={
 {op="tool",tool="rectangle",size={10,1,8},segments=6},
 {op="tool",tool="noise",frequency=.46,strength=1.7,seed=27},
 {op="tool",tool="attribute",channel="Rock",brush={action="duplicateUV"}},
 {op="tool",tool="attribute",brush={action="clearUV"}}}}
t.apply{revision=d.revision}`)
			execute(`t.set_tool{revision=t.inspector().revision,tool="inspect"}`)
			execute(`t.set_view{mode="Shaded",frame=true,diagnostics={uvSet="Rock",indices="triangle",material="checkerboard",checkerDensity=10,normalVectors=true,normalLength=.3},selection={mode="face",ids={29,30,31,32}}}`)
			execute(`local v=t.view()
assert(v.diagnosticsActive and v.diagnostics.checkerDensity==10 and #v.selection.edit.faces==4)
assert(v.uvSets[1]=="Rock" and v.diagnostics.uvSet=="Rock")
local p=t.pick{origin={1,8,.2},direction={0,-1,0}}
assert(p.hit and p.uvSet=="Rock" and math.abs(p.uv[1]-p.activeUV[1])>.2)
assert(p.uv[1]==p.weights["UV.Rock.U"] and p.uv[2]==p.weights["UV.Rock.V"])`)
			checker := capture("inspection")
			// With UV0 cleared the active stream falls back to terrain XZ.
			// The same checker should change at the very same camera pose.
			execute(`t.set_view{diagnostics={uvSet=""}}`)
			if bytes.Equal(checker, capture("inspection_active")) {
				panic("switching UV sets had no effect on the terrain render")
			}
			execute(`
local s=t.view().selection
t.set_tool{revision=t.inspector().revision,tool="transform",settings={selection=s.edit}}`)
			execute(`t.set_view{selection={gizmo="move",frame="object"}}`)
			gizmo := capture("handles")
			if bytes.Equal(gizmo, checker) {
				panic("missing inspector change")
			}
			execute(`t.set_view{selection={mode="object",gizmo="move"}}`)
			execute(`t.set_tool{revision=t.inspector().revision,tool="lattice",point=17,
 settings={size={8,3,6},cageX=3,cageY=3,cageZ=3,strength=1}}`)
			execute(`local i=t.inspector()
assert(i.point==17 and i.cage.count==27 and i.cage.position)`)
			if bytes.Equal(gizmo, capture("lattice")) {
				panic("lattice cage render unchanged")
			}
			host.RunOnMainThread(func() { cleanup(); os.RemoveAll(root); fmt.Println("mesh-terrain-inspection passed"); os.Exit(0) })
		}()
	})
}
