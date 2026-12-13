//go:build editor && debug

package integration_testing

import (
	"fmt"
	"image"
	"math"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
	vg "kaijuengine.com/rendering/virtual_geometry"
	"kaijuengine.com/rendering/virtual_geometry/fixture"
)

func init() { tests["virtualized-geometry"] = testVirtualizedGeometry }

// Exercise the same two-material, 2,097,152 triangle fixture as Adventure.
func testVirtualizedGeometry(host *engine.Host) {
	view, _ := host.RenderViews.Default()
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionBasic)
	if err != nil {
		panic(err)
	}
	tex, err := host.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
	if err != nil {
		panic(err)
	}
	const cells = 1024
	var sections [2]rendering.DrawInstance
	for section := range 2 {
		verts, indices := fixture.Arch(cells, section)
		h, err := vg.Build(verts, indices, nil)
		if err != nil {
			panic(err)
		}
		mesh := host.MeshCache().MeshWithGeometry(fmt.Sprintf("arch-%d", section), verts, indices, h)
		e := engine.NewEntity(host.WorkGroup())
		e.Transform.SetPosition(matrix.Vec3{0, 0, -30})
		sd := shader_data_registry.Create("basic")
		sections[section] = sd
		sd.(*shader_data_registry.ShaderDataStandard).Color = matrix.ColorWhite()
		e.OnDestroy.Add(sd.Destroy)
		host.Drawings.AddDrawing(rendering.Drawing{Material: mat.CreateInstance([]*rendering.Texture{tex}), Mesh: mesh, ShaderData: sd, Transform: &e.Transform, ViewCuller: &host.Cameras.Primary})
	}
	var shaded rendering.GeometryStats
	var reference *image.RGBA
	modes := []rendering.GeometryViewMode{rendering.GeometryShaded, rendering.GeometryClusters, rendering.GeometryGroups, rendering.GeometryDetail, rendering.GeometryError, rendering.GeometryResidency, rendering.GeometryCulling, rendering.GeometryOriginal}
	for i, mode := range modes {
		host.RunAfterFrames(100+i*5, func() {
			stats := view.GeometryStats()
			fmt.Printf("%s %+v\n", mode, stats)
			if stats.SourceTriangles != 2*cells*cells || stats.Triangles == 0 {
				panic("missing arch geometry")
			}
			if i == 0 {
				shaded = stats
				if os.Getenv("KAIJU_VERIFY_GEOMETRY") == "1" && (stats.VerifiedGPUFrames == 0 || stats.IndirectPages == 0) {
					panic("Vulkan indirect selection did not run")
				}
				if stats.Triangles >= stats.SourceTriangles || stats.ResidentPages <= 2 || stats.Clusters == 0 {
					panic("hierarchy did not refine")
				}
				view.SetGeometryFrozen(true)
			} else if mode == rendering.GeometryOriginal {
				if stats.Triangles != stats.SourceTriangles {
					panic("reference view incomplete")
				}
			} else if stats.Triangles != shaded.Triangles {
				panic("frozen geometry changed")
			}
			img, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			if err = writeScreenshotImage(img, "integration_geometry_"+mode.String()+".png"); err != nil {
				panic(err)
			}
			if i == 0 {
				reference = img
			}
			if i+1 == len(modes) {
				compareGeometrySilhouettes(reference, img)
				testGeometryPressure(host, view, sections)
				return
			}
			view.SetGeometryView(modes[i+1])
		})
	}
}

// Ignore a one-pixel silhouette band, then compare interior coverage and
// foreground color, using the full-resolution draw as the reference.
func compareGeometrySilhouettes(cut, original *image.RGBA) {
	diff := measureGeometryDifference(cut, original)
	fmt.Printf("Arch: %d foreground pixels, %d interior errors, RGB RMSE %.3f/255\n", diff.Pixels, diff.Holes, diff.RMSE)
	if !diff.acceptable() {
		panic("arch differs from reference")
	}
}

type geometryDifference struct {
	Pixels, Holes int
	RMSE          float64
}

func (d geometryDifference) acceptable() bool {
	return d.Pixels >= 1000 && d.Holes == 0 && d.RMSE <= 8
}

func measureGeometryDifference(cut, original *image.RGBA) geometryDifference {
	if cut.Bounds() != original.Bounds() {
		panic("arch frame size changed")
	}
	bg := original.RGBAAt(0, 0)
	pixels, holes := 0, 0
	var squared float64
	for y := 1; y < original.Bounds().Dy()-1; y++ {
		for x := 1; x < original.Bounds().Dx()-1; x++ {
			a, b := original.RGBAAt(x, y), cut.RGBAAt(x, y)
			if (a == bg) != (b == bg) {
				interior := true
				for j := -1; j <= 1; j++ {
					for i := -1; i <= 1; i++ {
						if (original.RGBAAt(x+i, y+j) == bg) != (a == bg) {
							interior = false
						}
					}
				}
				if interior {
					holes++
				}
			} else if a != bg {
				pixels++
				r, g, b := int(a.R)-int(b.R), int(a.G)-int(b.G), int(a.B)-int(b.B)
				squared += float64(r*r + g*g + b*b)
			}
		}
	}
	rmse := math.Sqrt(squared / float64(max(1, 3*pixels)))
	return geometryDifference{pixels, holes, rmse}
}

func testGeometryPressure(host *engine.Host, view *rendering.RenderView, sections [2]rendering.DrawInstance) {
	view.SetGeometryView(rendering.GeometryShaded)
	view.SetGeometryFrozen(false)
	settings := vg.DefaultSettings()
	settings.MemoryBudgetMiB = 4
	settings.UploadBudgetMiB = 1
	host.MeshCache().SetGeometrySettings(settings)
	for frame := range 180 {
		host.RunAfterFrames(frame+3, func() {
			stats := view.GeometryStats()
			if stats.PoolBytes > 4<<20 || stats.UploadedBytes > 1<<20 || stats.Triangles == 0 {
				panic("page streaming budget or coverage failure")
			}
			if frame%30 == 0 {
				// Visit disjoint working sets. A fixed oversubscribed cut
				// would retain its entire coarse frontier indefinitely.
				active := (frame / 30) % 2
				sections[active].Activate()
				sections[1-active].Deactivate()
				y := matrix.Float(10 - active*20)
				host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, y, -23}, matrix.Vec3{0, y, -30})
			}
			if frame == 179 {
				fmt.Printf("Pressure: %+v\n", stats)
				if stats.Evictions == 0 {
					panic("pressure did not evict pages")
				}
				os.Exit(0)
			}
		})
	}
}
