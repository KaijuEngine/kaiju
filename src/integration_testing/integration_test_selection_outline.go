/******************************************************************************/
/* integration_test_selection_outline.go                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package integration_testing

import (
	"fmt"
	"image"
	"image/color"
	"log/slog"
	"math"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

const (
	selectionOutlineScreenshotOutput    = "integration_test_selection_outline_occluder.png"
	selectedPairOutlineScreenshotOutput = "integration_test_selection_outline_selected_pair.png"
)

func init() {
	tests["selection-outline-temporal"] = testTemporalSelectionOutline
	tests["selection-outline-occluder"] = IntegrationTestSelectionOutlineOccluder
	tests["selection-outline-selected-pair"] = IntegrationTestSelectionOutlineSelectedPair
}

// A sloping cube edge crosses pixel centers throughout the eight jitter
// phases. Compare the actual orange mask, not just its total area.
func testTemporalSelectionOutline(host *engine.Host) {
	view, _ := host.RenderViews.Default()
	display, _ := rendering.ViewportPreset("production")
	display.Helpers = true
	if err := view.SetViewportDisplay(display, rendering.GridXZ, 1); err != nil {
		panic(err)
	}
	view.SetSkyEnvironment(rendering.SkyEnvironment{
		Zenith: matrix.Vec3One(), Horizon: matrix.Vec3One(), Ground: matrix.Vec3One(), Exposure: .25,
	})
	view.SetTemporalAA(true)
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{1, 1.5, 3}, matrix.Vec3Zero())
	data := shader_data_registry.Create("basic")
	shader_data_registry.StandardShaderDataFlagsSet(data, shader_data_registry.ShaderDataStandardFlagOutline)
	shader_data_registry.StandardShaderDataOutlineGroupSet(data, 1)
	addBasicDrawing(host, rendering.NewMeshTexturableCube(host.MeshCache()), data, engine.NewEntity(host.WorkGroup()))
	var first *image.RGBA
	upscaled := false
	var check func(int)
	check = func(n int) {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if n == 0 {
			first = img
			if countOutlinePixels(first, first.Bounds()) < 100 {
				panic("missing selection outline")
			}
		} else {
			changed := 0
			for y := range img.Rect.Dy() {
				for x := range img.Rect.Dx() {
					if isOutlinePixel(first.RGBAAt(x, y)) != isOutlinePixel(img.RGBAAt(x, y)) {
						changed++
					}
				}
			}
			if changed != 0 {
				panic(fmt.Sprintf("stationary selection moved on frame %d: %d pixels", n, changed))
			}
		}
		if n == 8 {
			fmt.Printf("Stationary cube selection stable across eight jitter phases (upscaled=%t)\n", upscaled)
			if !upscaled {
				upscaled = true
				if err := view.SetTemporalScale(2.0 / 3); err != nil {
					panic(err)
				}
				host.RunAfterFrames(32, func() { check(0) })
				return
			}
			os.Exit(0)
		}
		host.RunAfterFrames(1, func() { check(n + 1) })
	}
	host.RunAfterFrames(24, func() { check(0) })
}

func IntegrationTestSelectionOutlineOccluder(host *engine.Host) {
	sphereCenter, sphereRadius := createSelectionOutlineScene(host, false)
	host.RunAfterFrames(8, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			slog.Error("selection outline integration test failed", "error", err)
			os.Exit(1)
		}
		if err := assertSelectionOutlineOccluder(host, img, sphereCenter, sphereRadius); err != nil {
			if writeErr := writeScreenshotImage(img, selectionOutlineScreenshotOutput); writeErr != nil {
				slog.Error("failed to write selection outline screenshot", "error", writeErr)
			}
			slog.Error("selection outline integration test failed", "error", err)
			os.Exit(1)
		}
		if err := writeScreenshotImage(img, selectionOutlineScreenshotOutput); err != nil {
			slog.Error("failed to write selection outline screenshot", "error", err)
			os.Exit(1)
		}
		os.Exit(0)
	})
}

func IntegrationTestSelectionOutlineSelectedPair(host *engine.Host) {
	sphereCenter, sphereRadius := createSelectionOutlineScene(host, true)
	host.RunAfterFrames(8, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			slog.Error("selected pair outline integration test failed", "error", err)
			os.Exit(1)
		}
		if err := assertSelectionOutlineSelectedPair(host, img, sphereCenter, sphereRadius); err != nil {
			if writeErr := writeScreenshotImage(img, selectedPairOutlineScreenshotOutput); writeErr != nil {
				slog.Error("failed to write selected pair outline screenshot", "error", writeErr)
			}
			slog.Error("selected pair outline integration test failed", "error", err)
			os.Exit(1)
		}
		if err := writeScreenshotImage(img, selectedPairOutlineScreenshotOutput); err != nil {
			slog.Error("failed to write selected pair outline screenshot", "error", err)
			os.Exit(1)
		}
		os.Exit(0)
	})
}

func createSelectionOutlineScene(host *engine.Host, selectSphere bool) (matrix.Vec3, float32) {
	host.PrimaryCamera().SetPositionAndLookAt(
		matrix.NewVec3(0, 4.0, 5.2),
		matrix.NewVec3(0, 0, 0),
	)

	floorData := shader_data_registry.Create("basic")
	floorData.(*shader_data_registry.ShaderDataStandard).Color = matrix.ColorWhite()
	shader_data_registry.StandardShaderDataFlagsSet(
		floorData, shader_data_registry.ShaderDataStandardFlagOutline)
	shader_data_registry.StandardShaderDataOutlineGroupSet(floorData, 1)
	floor := engine.NewEntity(host.WorkGroup())
	floor.Transform.SetScale(matrix.NewVec3(5.0, 1.0, 5.0))
	addBasicDrawing(host, rendering.NewMeshPlane(host.MeshCache()), floorData, floor)

	const sphereRadius = 0.65
	sphereCenter := matrix.NewVec3(0.0, sphereRadius, 0.0)
	sphereData := shader_data_registry.Create("basic")
	sphereData.(*shader_data_registry.ShaderDataStandard).Color = matrix.ColorSky()
	if selectSphere {
		shader_data_registry.StandardShaderDataFlagsSet(
			sphereData, shader_data_registry.ShaderDataStandardFlagOutline)
		shader_data_registry.StandardShaderDataOutlineGroupSet(sphereData, 2)
	}
	sphere := engine.NewEntity(host.WorkGroup())
	sphere.Transform.SetPosition(sphereCenter)
	sphere.Transform.SetScale(matrix.NewVec3(sphereRadius, sphereRadius, sphereRadius))
	addBasicDrawing(host, rendering.NewMeshSphere(host.MeshCache(), 1, 48, 48), sphereData, sphere)

	return sphereCenter, sphereRadius
}

func addBasicDrawing(host *engine.Host, mesh *rendering.Mesh, sd rendering.DrawInstance, entity *engine.Entity) {
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionBasic)
	if err != nil {
		panic("you've probably got the wrong asset database path")
	}
	tex, err := host.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
	if err != nil {
		panic("you've probably got the wrong asset database path")
	}
	host.Drawings.AddDrawing(rendering.Drawing{
		Material:   mat.CreateInstance([]*rendering.Texture{tex}),
		Mesh:       mesh,
		ShaderData: sd,
		Transform:  &entity.Transform,
		ViewCuller: &host.Cameras.Primary,
	})
}

func assertSelectionOutlineOccluder(host *engine.Host, img *image.RGBA, sphereCenter matrix.Vec3, sphereRadius float32) error {
	outlinePixels := countOutlinePixels(img, img.Bounds())
	if outlinePixels < 40 {
		return fmt.Errorf("expected visible outline around selected floor, found %d outline pixels", outlinePixels)
	}

	centerX, centerY, radius, ok := projectedSphereBounds(host, img, sphereCenter, sphereRadius)
	if !ok {
		return fmt.Errorf("failed to project sphere into screenshot")
	}
	// Only the lower half, the far edge of the selected floor (which is
	// correctly outlined) passes behind the top of the sphere
	haloBounds := annulusBounds(img.Bounds(), centerX, centerY, radius+8)
	haloBounds.Min.Y = int(centerY)
	haloPixels := countOutlinePixelsInAnnulus(img, centerX, centerY, radius-5, radius+8, haloBounds)
	if haloPixels > 4 {
		return fmt.Errorf("expected no selected outline around unselected sphere, found %d outline pixels", haloPixels)
	}
	return nil
}

func assertSelectionOutlineSelectedPair(host *engine.Host, img *image.RGBA, sphereCenter matrix.Vec3, sphereRadius float32) error {
	outlinePixels := countOutlinePixels(img, img.Bounds())
	if outlinePixels < 80 {
		return fmt.Errorf("expected visible outline around selected objects, found %d outline pixels", outlinePixels)
	}

	centerX, centerY, radius, ok := projectedSphereBounds(host, img, sphereCenter, sphereRadius)
	if !ok {
		return fmt.Errorf("failed to project sphere into screenshot")
	}
	haloBounds := annulusBounds(img.Bounds(), centerX, centerY, radius+8)
	haloPixels := countOutlinePixelsInAnnulus(img, centerX, centerY, radius-5, radius+8, haloBounds)
	if haloPixels < 20 {
		return fmt.Errorf("expected selected sphere boundary outline, found %d outline pixels", haloPixels)
	}
	// The outline is drawn outside of the silhouette, so nothing inside of the
	// sphere should be painted over
	insidePixels := countOutlinePixelsInAnnulus(img, centerX, centerY, 0, radius-3, haloBounds)
	if insidePixels > 0 {
		return fmt.Errorf("expected no outline inside of the selected sphere, found %d outline pixels", insidePixels)
	}
	outsidePixels := countOutlinePixelsInAnnulus(img, centerX, centerY, radius+0.5, radius+2.5, haloBounds)
	if outsidePixels < 20 {
		return fmt.Errorf("expected outline just outside of the selected sphere, found %d outline pixels", outsidePixels)
	}
	return nil
}

func projectedSphereBounds(host *engine.Host, img *image.RGBA, center matrix.Vec3, radius float32) (float64, float64, float64, bool) {
	cam := host.PrimaryCamera()
	centerPx, ok := projectWorldToImage(host, img, center)
	if !ok {
		return 0, 0, 0, false
	}
	rightPx, ok := projectWorldToImage(host, img, center.Add(cam.Right().Scale(matrix.Float(radius))))
	if !ok {
		return 0, 0, 0, false
	}
	radiusPx := math.Hypot(
		float64(rightPx.X()-centerPx.X()),
		float64(rightPx.Y()-centerPx.Y()),
	)
	return float64(centerPx.X()), float64(centerPx.Y()), radiusPx, radiusPx > 1
}

func projectWorldToImage(host *engine.Host, img *image.RGBA, pos matrix.Vec3) (matrix.Vec2, bool) {
	cam := host.PrimaryCamera()
	screen, ok := matrix.Mat4ToScreenSpace(pos, cam.View(), cam.Projection(), cam.Viewport())
	if !ok {
		return matrix.Vec2{}, false
	}
	scaleX := float32(img.Bounds().Dx()) / float32(host.Window.Width())
	scaleY := float32(img.Bounds().Dy()) / float32(host.Window.Height())
	// The Vulkan projection already flips Y, so screen space is top-down
	x := float32(screen.X()) * scaleX
	y := float32(screen.Y()) * scaleY
	return matrix.NewVec2(matrix.Float(x), matrix.Float(y)), true
}

func countOutlinePixels(img *image.RGBA, bounds image.Rectangle) int {
	count := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if isOutlinePixel(img.RGBAAt(x, y)) {
				count++
			}
		}
	}
	return count
}

func countOutlinePixelsInAnnulus(img *image.RGBA, cx, cy, innerRadius, outerRadius float64, bounds image.Rectangle) int {
	count := 0
	innerRadius = math.Max(0, innerRadius)
	inner2 := innerRadius * innerRadius
	outer2 := outerRadius * outerRadius
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			dx := float64(x) - cx
			dy := float64(y) - cy
			d2 := dx*dx + dy*dy
			if d2 >= inner2 && d2 <= outer2 && isOutlinePixel(img.RGBAAt(x, y)) {
				count++
			}
		}
	}
	return count
}

func annulusBounds(imgBounds image.Rectangle, cx, cy, radius float64) image.Rectangle {
	return image.Rect(
		clampPixel(float32(cx-radius), float32(imgBounds.Dx())),
		clampPixel(float32(cy-radius), float32(imgBounds.Dy())),
		clampPixel(float32(cx+radius), float32(imgBounds.Dx()))+1,
		clampPixel(float32(cy+radius), float32(imgBounds.Dy()))+1,
	)
}

func isOutlinePixel(c color.RGBA) bool {
	return isColorNear(c, color.RGBA{R: 251, G: 84, B: 43, A: 255}, 20)
}
