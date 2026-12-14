//go:build editor

package integration_testing

import (
	"fmt"
	"image"
	"image/color"
	"os"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

func init() { tests["vfx-library"] = vfxLibrary }

// Capture the actual game bindings, including texture masks, light receivers
// and automatic GPU selection. Compare each frozen pose against the same
// camera with that effect hidden, so the floor alone can't pass the test.
func vfxLibrary(host *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	view, _ := host.RenderViews.Default()
	view.SetClusteredLighting(true)
	view.SetSkyEnvironment(rendering.SkyEnvironment{
		Exposure: 1, Zenith: matrix.Vec3{.014, .021, .043},
		Horizon: matrix.Vec3{.008, .011, .024}, Ground: matrix.Vec3{.004, .006, .012},
	})
	floor, material := newPBRTestSphereDrawing(host)
	floor.Mesh = rendering.NewMeshCube(host.MeshCache())
	floor.Transform.SetScale(matrix.Vec3{24, .1, 24})
	floor.Transform.SetPosition(matrix.Vec3{0, -.055, 0})
	material.VertColors = matrix.Color{.18, .18, .23, 1}
	material.MeRoEmAo = matrix.Vec4{0, .92, 0, 1}
	host.Drawings.AddDrawing(floor)
	lib := vfx.Library()
	const cols, width, height, caption = 6, 448, 252, 36
	const stride = height + caption
	// Each featured effect takes a 2x2 block in place of its own cell.
	featured := map[string]image.Point{
		"violet-ascension": {0, 0}, "arcane-charge": {2, 0},
		"silkwing": {0, 2}, "ashen-dawn": {2, 2}, "moon-jelly": {0, 4},
	}
	rows := (len(lib) + 3*len(featured) + cols - 1) / cols
	taken := make([]bool, rows*cols)
	for _, pos := range featured {
		i := pos.Y*cols + pos.X
		taken[i], taken[i+1], taken[i+cols], taken[i+cols+1] = true, true, true, true
	}
	sheet := image.NewRGBA(image.Rect(0, 0, cols*width, rows*stride))
	draw.Draw(sheet, sheet.Bounds(), image.NewUniform(color.RGBA{11, 13, 21, 255}), image.Point{}, draw.Src)
	f, err := opentype.Parse(goregular.TTF)
	must(err)
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 16, DPI: 72})
	must(err)
	label := font.Drawer{Dst: sheet, Face: face, Src: image.NewUniform(color.RGBA{222, 225, 238, 255})}
	cell := 0
	add := func(p vfx.Preset, img *image.RGBA) {
		x, y, span := 0, 0, 2
		if p.ID == "ashen-dawn" {
			must(writeScreenshotImage(img, "integration_test_ashen_dawn.png"))
		}
		if pos, ok := featured[p.ID]; ok {
			x, y = pos.X*width, pos.Y*stride
		} else {
			for taken[cell] {
				cell++
			}
			x, y, span = cell%cols*width, cell/cols*stride, 1
			cell++
		}
		rect := image.Rect(x+3, y+3, x+width*span-3, y+stride*span-caption)
		if !rect.In(sheet.Bounds()) {
			panic("VFX gallery clipped " + p.Name)
		}
		// Crop centrally to fill each cell without distorting circular effects.
		src := img.Bounds()
		if w := src.Dy() * rect.Dx() / rect.Dy(); w < src.Dx() {
			src.Min.X = (src.Dx() - w) / 2
			src.Max.X = src.Min.X + w
		} else {
			h := src.Dx() * rect.Dy() / rect.Dx()
			src.Min.Y = (src.Dy() - h) / 2
			src.Max.Y = src.Min.Y + h
		}
		draw.CatmullRom.Scale(sheet, rect, img, src, draw.Src, nil)
		label.Dot = fixed.P(x+13, rect.Max.Y+24)
		label.DrawString(p.Name)
	}
	capture := func() *image.RGBA {
		img, err := captureScreenshotImage(host)
		must(err)
		return img
	}
	videoPath := os.Getenv("KAIJU_VFX_LIBRARY_VIDEO")
	var recorder *videoRecorder
	var next func(int)
	next = func(i int) {
		if i == len(lib) {
			if recorder != nil {
				must(host.WaitForRenderThread())
				must(recorder.Stop())
			} else {
				must(writeScreenshotImage(sheet, "integration_test_vfx_library.png"))
			}
			face.Close()
			material.Destroy()
			os.Exit(0)
		}
		p := lib[i]
		plan, err := vfx.CompilePreset(p.ID)
		must(err)
		player, err := effects.New(host, plan)
		must(err)
		cam := host.PrimaryCamera()
		cam.SetFOV(43)
		eye, aim := matrix.Vec3{.6, 2.45, 4.95}, matrix.Vec3{0, 1, 0}
		material.Activate()
		switch p.ID {
		case "moon-jelly":
			material.Deactivate()
			eye, aim = matrix.Vec3{.35, 1.58, 4.22}, matrix.Vec3{0, 1.36, 0}
		case "rose-gale":
			eye, aim = matrix.Vec3{.25, 1.73, 4.14}, matrix.Vec3{0, 1.32, 0}
		case "iris-gate":
			eye, aim = matrix.Vec3{1.53, 1.52, 4.12}, matrix.Vec3{0, 1.31, 0}
		case "festival-sky":
			material.Deactivate()
			eye, aim = matrix.Vec3{0, 1.12, 4.62}, matrix.Vec3{0, 1.39, 0}
		case "pulse-trace":
			eye, aim = matrix.Vec3{0, 1.88, 3.97}, matrix.Vec3{0, 1.19, 0}
		case "ashen-dawn":
			eye, aim = matrix.Vec3{0, 1.72, 4.8}, matrix.Vec3{0, 1.30, 0}
		case "silkwing":
			material.Deactivate()
			eye, aim = matrix.Vec3{0, 1.28, 4}, matrix.Vec3{0, 1.28, 0}
		case "solar-wind":
			material.Deactivate()
			eye, aim = matrix.Vec3{1.8, 2.1, 4.9}, matrix.Vec3Zero()
		case "event-horizon":
			material.Deactivate()
			eye, aim = matrix.Vec3{1, 2.35, 4.15}, matrix.Vec3{0, 1.26, 0}
		case "violet-ascension":
			eye, aim = matrix.Vec3{0, 3.7, 6.18}, matrix.Vec3{0, 1.32, 0}
		case "skyfall":
			eye, aim = matrix.Vec3{0, 3.1, 4.6}, matrix.Vec3{0, .66, 0}
		case "campfire":
			eye, aim = matrix.Vec3{.6, 2, 4.9}, matrix.Vec3{.46, 1.33, 0}
		case "double-pulse", "frost-crown":
			eye, aim = matrix.Vec3{0, 3.4, 4.5}, matrix.Vec3{0, .55, 0}
		}
		cam.SetPositionAndLookAt(eye, aim)
		if videoPath != "" {
			// Pre-roll continuous effects. Show the full lead-in to each
			// burst, then cut directly to the next composition.
			lead, frames := 0, 90
			switch p.ID {
			case "campfire", "lantern-glen", "solar-wind", "silver-rain", "silkwing", "ashen-dawn",
				"moon-jelly", "rose-gale", "iris-gate", "pulse-trace":
				lead = 110
			case "frost-crown", "double-pulse", "verdant-mend":
				frames = 60
			case "violet-ascension":
				frames = 150
			case "event-horizon":
				frames = 120
			}
			for range lead {
				player.Step(vfx.Tick, matrix.Vec3{})
			}
			if recorder == nil {
				recorder, err = startVideoRecording(host, videoRecordingOptions{OutputPath: videoPath, FPS: 30})
				must(err)
			}
			var advance func()
			advance = func() {
				if frames == 0 {
					player.Close()
					next(i + 1)
					return
				}
				player.Step(2*vfx.Tick, matrix.Vec3{})
				frames--
				host.RunAfterFrames(1, advance)
			}
			advance()
			return
		}
		for range int(p.PreviewTime/vfx.Tick+.5) + 1 {
			player.Step(vfx.Tick, matrix.Vec3{})
		}
		live := 0
		for j := range plan.Layers() {
			n, drops := player.LayerStats(j)
			if drops != 0 {
				panic(fmt.Sprintf("%s / %s dropped %d", p.ID, plan.LayerName(j), drops))
			}
			live += n
		}
		host.RunAfterFrames(8, func() {
			img := capture()
			player.SetVisible(false)
			host.RunAfterFrames(6, func() {
				bg := capture()
				changed := 0
				for k := 0; k < len(img.Pix); k += 4 {
					for ch := range 3 {
						if matrix.Abs(int(img.Pix[k+ch])-int(bg.Pix[k+ch])) > 12 {
							changed++
							break
						}
					}
				}
				fmt.Printf("%s at %.2fs: %d live, %d changed pixels\n", p.ID, p.PreviewTime, live, changed)
				if live == 0 || changed < img.Bounds().Dy()/2 {
					panic("missing effect: " + p.ID)
				}
				add(p, img)
				player.Close()
				next(i + 1)
			})
		})
	}
	host.RunAfterFrames(3, func() { next(0) })
}
