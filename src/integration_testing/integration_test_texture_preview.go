//go:build editor && debug

package integration_testing

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"time"

	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_overlay/texture_preview"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering/textures"
)

func init() { tests["texture-preview"] = testStageTexturePreview }

type texturePreviewTestEditor struct {
	*workspaceTestEditor
	stage   *stage_workspace.StageWorkspace
	blurred int
}

func (e *texturePreviewTestEditor) BlurInterface() {
	e.blurred++
	if e.blurred == 1 && e.stage != nil {
		e.stage.Blur()
	}
}

func (e *texturePreviewTestEditor) FocusInterface() {
	e.blurred = max(0, e.blurred-1)
	if e.blurred == 0 && e.stage != nil {
		e.stage.Focus()
	}
}

func encodeTestPNG(img image.Image) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func makeLandscapeTestPNG() []byte {
	const w, h = 640, 240
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			border := x < 8 || y < 8 || x >= w-8 || y >= h-8
			grid := (x%64 < 2) || (y%48 < 2)
			var c color.NRGBA
			switch {
			case border:
				c = color.NRGBA{R: 255, G: 215, B: 85, A: 255}
			case grid:
				c = color.NRGBA{R: 235, G: 240, B: 250, A: 255}
			default:
				r := uint8(35 + (x*190)/w)
				g := uint8(70 + (y*150)/h)
				b := uint8(190 - (x*120)/w)
				c = color.NRGBA{R: r, G: g, B: b, A: 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return encodeTestPNG(img)
}

func makePortraitTestPNG() []byte {
	const w, h = 240, 640
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			border := x < 8 || y < 8 || x >= w-8 || y >= h-8
			stripe := ((x+y)/28)%2 == 0
			var c color.NRGBA
			switch {
			case border:
				c = color.NRGBA{R: 95, G: 230, B: 170, A: 255}
			case stripe:
				c = color.NRGBA{R: uint8(45 + (y*160)/h), G: 95, B: uint8(195 - (y*90)/h), A: 255}
			default:
				c = color.NRGBA{R: uint8(25 + (x*130)/w), G: uint8(130 + (y*90)/h), B: 140, A: 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return encodeTestPNG(img)
}

func makeSquareNearestTestPNG() []byte {
	const w, h = 32, 32
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	palette := []color.NRGBA{
		{R: 220, G: 65, B: 75, A: 255},
		{R: 75, G: 195, B: 120, A: 255},
		{R: 70, G: 145, B: 235, A: 255},
		{R: 245, G: 195, B: 65, A: 255},
	}
	for y := range h {
		for x := range w {
			idx := ((x / 4) + (y / 4)) % len(palette)
			if x == 0 || y == 0 || x == w-1 || y == h-1 {
				img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			} else {
				img.SetNRGBA(x, y, palette[idx])
			}
		}
	}
	return encodeTestPNG(img)
}

func makeTransparentTestPNG() []byte {
	const w, h = 320, 320
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	cx, cy := float64(w)*0.5, float64(h)*0.5
	for y := range h {
		for x := range w {
			dx := float64(x) + 0.5 - cx
			dy := float64(y) + 0.5 - cy
			dist := math.Hypot(dx, dy)
			switch {
			case dist < 68:
				img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 95, B: 105, A: 255})
			case dist < 118:
				img.SetNRGBA(x, y, color.NRGBA{R: 80, G: 195, B: 255, A: 140})
			case dist < 142:
				img.SetNRGBA(x, y, color.NRGBA{R: 250, G: 215, B: 90, A: 225})
			default:
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
			}
		}
	}
	return encodeTestPNG(img)
}

func testStageTexturePreview(host *engine.Host) {
	baseEd, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	ed := &texturePreviewTestEditor{workspaceTestEditor: baseEd}
	fail := func(msg string) {
		ed.cleanup()
		panic("texture-preview: " + msg)
	}
	must := func(err error) {
		if err != nil {
			fail(err.Error())
		}
	}

	fs := ed.ProjectFileSystem()
	must(fs.WriteFile(pfs.ProjectConfigFile, []byte("{}"), 0644))
	must(fs.MkdirAll("Content", 0755))
	must(ed.Cache().SetFolder("Content"))

	landscape, err := db.CreateDocumentAt(fs, ed.Cache(), "Content/Landscape.png", makeLandscapeTestPNG())
	must(err)
	portrait, err := db.CreateDocumentAt(fs, ed.Cache(), "Content/Portrait.png", makePortraitTestPNG())
	must(err)
	square, err := db.CreateDocumentAt(fs, ed.Cache(), "Content/SquarePixel.png", makeSquareNearestTestPNG())
	must(err)
	must(ed.Cache().SetTextureFilter(fs, square.Id(), "Nearest"))
	transparent, err := db.CreateDocumentAt(fs, ed.Cache(), "Content/TransparentEmblem.png", makeTransparentTestPNG())
	must(err)

	missingID := "missing-preview-texture"
	ed.Cache().IndexCachedContent(db.CachedContent{
		Path:    "Content/Missing.png",
		Missing: true,
		Config: db.ContentConfig{
			ID:   missingID,
			Name: "Missing",
			Type: (db.Texture{}).TypeName(),
		},
	})

	assets := host.AssetDatabase().(*editor_embedded_content.EditorContent)
	assets.Pfs = fs
	assets.SetProjectContentIndex(ed.Cache().List())
	must(ed.contentPreview.Initialize(ed))

	docs := map[string]*document.Document{}
	previousInspect := markup.InspectDocument
	markup.InspectDocument = func(path string, doc *document.Document) {
		docs[filepath.Base(path)] = doc
	}

	stage := new(stage_workspace.StageWorkspace)
	ed.stage = stage
	must(stage.Initialize(ed))
	stage.Open()
	ed.Events().OnContentAdded.Execute([]string{landscape.Id(), portrait.Id(), square.Id(), transparent.Id()})
	host.Updater.AddUpdate(stage.Update)
	host.SetFrameRateLimit(60)

	contentDoc := docs["stage_workspace_content.go.html"]
	if contentDoc == nil {
		fail("stage_workspace_content.go.html document not captured")
	}

	m := ed.StageView().Manager()
	entityA := m.AddEntity("MarkerA", matrix.Vec3{-1, 0, 0})
	entityB := m.AddEntity("MarkerB", matrix.Vec3{1, 0, 0})
	m.SelectEntity(entityA)
	camBefore := ed.StageView().Camera().Camera().Position()

	shot := func(name string) {
		takeScreenshotToFile(host, "integration_test_texture_preview_"+name+".png")
	}
	approx := func(a, b, tol float32) bool {
		return float32(math.Abs(float64(a-b))) <= tol
	}
	waitLoaded := func(next func(*texture_preview.Overlay)) {
		start := time.Now()
		var poll func()
		poll = func() {
			ov := stage.TexturePreview()
			if ov == nil {
				fail("preview overlay closed unexpectedly while waiting for load")
			}
			if ov.IsLoaded() || ov.ErrorText() != "" {
				host.RunAfterFrames(4, func() { next(ov) })
				return
			}
			if time.Since(start) > 15*time.Second {
				fail("timed out waiting for texture preview load")
			}
			host.RunAfterFrames(2, poll)
		}
		host.RunAfterFrames(2, poll)
	}
	assertModalSize := func(ov *texture_preview.Overlay) {
		modal := ov.Element("texturePreviewModal")
		if modal == nil {
			fail("missing texturePreviewModal")
		}
		ps := modal.UI.Layout().PixelSize()
		winW, winH := float32(host.Window.Width()), float32(host.Window.Height())
		if !approx(float32(ps.X())/winW, 0.90, 0.03) || !approx(float32(ps.Y())/winH, 0.90, 0.03) {
			fail(fmt.Sprintf("modal size (%v,%v) is not ~90%% of window (%v,%v)", ps.X(), ps.Y(), winW, winH))
		}
	}
	assertSuspended := func(want bool, label string) {
		if stage.IsBlurred != want || stage.UiMan.IsUpdateDisabled() != want {
			fail(fmt.Sprintf("%s: IsBlurred=%v IsUpdateDisabled=%v, want %v", label, stage.IsBlurred, stage.UiMan.IsUpdateDisabled(), want))
		}
	}

	var runLandscape, runPortrait, runSquare, runTransparent, runZoomPanFit, runErrorAndMenu, runRestore func()

	runLandscape = func() {
		must(stage.PreviewTexture(landscape.Id()))
		if !stage.IsBlurred {
			fail("landscape open: expected IsBlurred=true immediately")
		}
		waitLoaded(func(ov *texture_preview.Overlay) {
			assertSuspended(true, "landscape open")
			if ov.ErrorText() != "" {
				fail("landscape error: " + ov.ErrorText())
			}
			assertModalSize(ov)
			tw, th := ov.TextureSize()
			_, _, rw, rh := ov.ImageRect()
			if tw != 640 || th != 240 || !approx(rw/rh, float32(640)/float32(240), 0.01) {
				fail(fmt.Sprintf("landscape dims (%d,%d) rect (%v,%v)", tw, th, rw, rh))
			}
			shot("landscape")
			// Close via Close button.
			ov.Element("closeButton").UI.ExecuteEvent(ui.EventTypeClick)
			host.RunAfterFrames(3, func() {
				if stage.IsTexturePreviewOpen() {
					fail("close button did not dismiss preview")
				}
				assertSuspended(false, "after close button")
				runPortrait()
			})
		})
	}

	runPortrait = func() {
		must(stage.PreviewTexture(portrait.Id()))
		if !stage.IsBlurred {
			fail("portrait open: expected IsBlurred=true immediately")
		}
		waitLoaded(func(ov *texture_preview.Overlay) {
			assertSuspended(true, "portrait open")
			if ov.ErrorText() != "" {
				fail("portrait error: " + ov.ErrorText())
			}
			tw, th := ov.TextureSize()
			_, _, rw, rh := ov.ImageRect()
			if tw != 240 || th != 640 || !approx(rw/rh, float32(240)/float32(640), 0.01) {
				fail(fmt.Sprintf("portrait dims (%d,%d) rect (%v,%v)", tw, th, rw, rh))
			}
			shot("portrait")
			// Close via real backdrop click outside the modal.
			modalX, modalY, _, _ := ov.Element("texturePreviewModal").UI.ScreenBounds()
			winW, winH := float32(host.Window.Width()), float32(host.Window.Height())
			host.Window.Mouse.SetPosition(max(2, modalX*0.5), max(2, modalY*0.5), winW, winH)
			host.RunAfterFrames(2, func() {
				host.Window.Mouse.SetDown(hid.MouseButtonLeft)
				host.RunAfterFrames(2, func() {
					host.Window.Mouse.SetUp(hid.MouseButtonLeft)
					host.RunAfterFrames(3, func() {
						if stage.IsTexturePreviewOpen() {
							fail("backdrop click did not dismiss preview")
						}
						assertSuspended(false, "after backdrop click")
						runSquare()
					})
				})
			})
		})
	}

	runSquare = func() {
		must(stage.PreviewTexture(square.Id()))
		if !stage.IsBlurred {
			fail("square open: expected IsBlurred=true immediately")
		}
		waitLoaded(func(ov *texture_preview.Overlay) {
			assertSuspended(true, "square open")
			if ov.ErrorText() != "" {
				fail("square error: " + ov.ErrorText())
			}
			tw, th := ov.TextureSize()
			_, _, rw, rh := ov.ImageRect()
			if tw != 32 || th != 32 || !approx(rw/rh, 1.0, 0.01) {
				fail(fmt.Sprintf("square dims (%d,%d) rect (%v,%v)", tw, th, rw, rh))
			}
			tex, ok := host.TextureCache().Find(square.Id(), textures.TextureFilterNearest)
			if !ok || tex.Filter != textures.TextureFilterNearest {
				fail("expected Nearest filter preserved in TextureCache for square pixel texture")
			}
			shot("square")
			// Close via Escape key.
			host.Window.Keyboard.SetKeyDown(hid.KeyboardKeyEscape)
			host.RunAfterFrames(4, func() {
				host.Window.Keyboard.SetKeyUp(hid.KeyboardKeyEscape)
				if stage.IsTexturePreviewOpen() {
					fail("Escape did not dismiss preview")
				}
				assertSuspended(false, "after Escape")
				runTransparent()
			})
		})
	}

	runTransparent = func() {
		must(stage.PreviewTexture(transparent.Id()))
		if !stage.IsBlurred {
			fail("transparent open: expected IsBlurred=true immediately")
		}
		waitLoaded(func(ov *texture_preview.Overlay) {
			assertSuspended(true, "transparent open")
			if ov.ErrorText() != "" {
				fail("transparent error: " + ov.ErrorText())
			}
			shot("transparent")
			// Verify replacing an open preview keeps focus suspended (ed.blurred stays 1).
			if ed.blurred != 1 {
				fail(fmt.Sprintf("expected blurred=1 while transparent preview open, got %d", ed.blurred))
			}
			runZoomPanFit()
		})
	}

	runZoomPanFit = func() {
		must(stage.PreviewTexture(landscape.Id()))
		if ed.blurred != 1 {
			fail(fmt.Sprintf("replacing preview unbalanced blurred count: %d", ed.blurred))
		}
		waitLoaded(func(ov *texture_preview.Overlay) {
			fitZoom := ov.FitZoom()
			vp := ov.Element("previewViewport")
			vx, vy, vw, vh := vp.UI.ScreenBounds()
			winW, winH := float32(host.Window.Width()), float32(host.Window.Height())
			cursorX := vx + vw*0.62
			cursorY := vy + vh*0.46

			// Wheel zoom in 4 steps near an off-center cursor point.
			host.Window.Mouse.SetPosition(cursorX, cursorY, winW, winH)
			x0, y0, _, _ := ov.ImageRect()
			u0 := (cursorX - vx - x0) / ov.Zoom()
			v0 := (cursorY - vy - y0) / ov.Zoom()
			host.Window.Mouse.SetScroll(0, 4)

			host.RunAfterFrames(3, func() {
				if ov.Zoom() <= fitZoom*1.5 {
					fail(fmt.Sprintf("expected wheel zoom to enlarge image: zoom=%v fit=%v", ov.Zoom(), fitZoom))
				}
				x1, y1, _, _ := ov.ImageRect()
				u1 := (cursorX - vx - x1) / ov.Zoom()
				v1 := (cursorY - vy - y1) / ov.Zoom()
				if !approx(u1, u0, 0.5) || !approx(v1, v0, 0.5) {
					fail(fmt.Sprintf("cursor-centered zoom drifted: (%v,%v) -> (%v,%v)", u0, v0, u1, v1))
				}
				// Pan with left-click drag inside previewViewport.
				startX, startY := vx+vw*0.5, vy+vh*0.5
				host.Window.Mouse.SetPosition(startX, startY, winW, winH)
				host.Window.Mouse.SetDown(hid.MouseButtonLeft)
				host.RunAfterFrames(2, func() {
					host.Window.Mouse.SetPosition(startX-140, startY-60, winW, winH)
					host.RunAfterFrames(2, func() {
						panAfter := ov.Pan()
						if panAfter.X() == 0 && panAfter.Y() == 0 {
							fail("expected left-drag panning to move image")
						}
						host.Window.Mouse.SetUp(hid.MouseButtonLeft)
						host.RunAfterFrames(3, func() {
							if !stage.IsTexturePreviewOpen() {
								fail("releasing left mouse button after panning closed the preview")
							}
							shot("zoom_pan")
							// Drag from inside the image to outside the modal and release: preview must remain open.
							host.Window.Mouse.SetPosition(startX, startY, winW, winH)
							host.RunAfterFrames(1, func() {
								host.Window.Mouse.SetDown(hid.MouseButtonLeft)
								host.RunAfterFrames(2, func() {
									host.Window.Mouse.SetPosition(2, 2, winW, winH)
									host.RunAfterFrames(2, func() {
										host.Window.Mouse.SetUp(hid.MouseButtonLeft)
										host.RunAfterFrames(3, func() {
											if !stage.IsTexturePreviewOpen() {
												fail("dragging from image to outside modal and releasing closed the preview")
											}
											// Click Fit button to reset zoom & pan.
											ov.Element("fitButton").UI.ExecuteEvent(ui.EventTypeClick)
											host.RunAfterFrames(3, func() {
												if !stage.IsTexturePreviewOpen() {
													fail("clicking Fit closed the preview")
												}
												if !approx(ov.Zoom(), fitZoom, 1e-3) || ov.Pan() != matrix.Vec2Zero() {
													fail(fmt.Sprintf("Fit did not reset view: zoom=%v fit=%v pan=%v", ov.Zoom(), fitZoom, ov.Pan()))
												}
												runErrorAndMenu()
											})
										})
									})
								})
							})
						})
					})
				})
			})
		})
	}

	runErrorAndMenu = func() {
		must(stage.PreviewTexture(missingID))
		waitLoaded(func(ov *texture_preview.Overlay) {
			if ov.ErrorText() == "" {
				fail("expected inline error message for missing texture")
			}
			shot("error")
			stage.CloseTexturePreview()
			host.RunAfterFrames(3, func() {
				assertSuspended(false, "after error preview close")
				// Verify context menu works in both grid and list views with Preview at index 0,
				// and clicking Preview actually opens the preview with balanced focus counts.
				entry, ok := contentDoc.GetElementById(landscape.Id())
				if !ok {
					fail("missing landscape entry in Stage Content panel")
				}
				clickPreviewOption := func(viewName string, next func()) {
					ex, ey, ew, eh := entry.UI.ScreenBounds()
					winW, winH := float32(host.Window.Width()), float32(host.Window.Height())
					host.Window.Mouse.SetPosition(ex+ew*0.5, ey+eh*0.5, winW, winH)
					entry.UI.ExecuteEvent(ui.EventTypeRightClick)
					host.RunAfterFrames(3, func() {
						if !context_menu.IsOpen() {
							fail("expected context menu open in " + viewName + " view")
						}
						menuDoc := docs["context_menu.go.html"]
						if menuDoc == nil {
							fail("context_menu.go.html document not captured")
						}
						opts := menuDoc.GetElementsByClass("contextOption")
						if len(opts) == 0 || opts[0].InnerLabel().Text() != "Preview" {
							fail("expected Preview as first context menu option in " + viewName + " view")
						}
						shot("menu_" + viewName)
						opts[0].UI.ExecuteEvent(ui.EventTypeClick)
						waitLoaded(func(ov *texture_preview.Overlay) {
							if ov.ErrorText() != "" {
								fail(viewName + " preview from menu error: " + ov.ErrorText())
							}
							if ed.blurred != 1 {
								fail(fmt.Sprintf("%s menu preview left blurred=%d, want 1", viewName, ed.blurred))
							}
							assertSuspended(true, viewName+" menu preview open")
							stage.CloseTexturePreview()
							host.RunAfterFrames(3, func() {
								if ed.blurred != 0 {
									fail(fmt.Sprintf("%s menu preview close left blurred=%d, want 0", viewName, ed.blurred))
								}
								assertSuspended(false, viewName+" menu preview closed")
								next()
							})
						})
					})
				}
				clickPreviewOption("grid", func() {
					if listBtn, ok := contentDoc.GetElementById("listView"); ok {
						listBtn.UI.ExecuteEvent(ui.EventTypeClick)
					}
					host.RunAfterFrames(3, func() {
						clickPreviewOption("list", runRestore)
					})
				})
			})
		})
	}

	runRestore = func() {
		// Verify shared textures remain in TextureCache after closing preview.
		for _, id := range []string{landscape.Id(), portrait.Id(), transparent.Id()} {
			if _, ok := host.TextureCache().Find(id, textures.TextureFilterLinear); !ok {
				fail("shared linear texture missing from cache after preview close: " + id)
			}
		}
		if _, ok := host.TextureCache().Find(square.Id(), textures.TextureFilterNearest); !ok {
			fail("shared nearest texture missing from cache after preview close")
		}
		// Verify Stage selection, navigation state, and asset drag-start resume cleanly.
		m.ClearSelection()
		m.SelectEntity(entityB)
		if sel := m.Selection(); len(sel) != 1 || sel[0] != entityB {
			fail("Stage entity selection did not restore after closing preview")
		}
		camAfter := ed.StageView().Camera().Camera().Position()
		if camAfter != camBefore {
			fail("Stage camera unexpectedly moved while preview was open")
		}
		entry, _ := contentDoc.GetElementById(landscape.Id())
		entry.UI.ExecuteEvent(ui.EventTypeDragStart)
		if !windowing.HasDragData() {
			fail("Content panel asset drag-start did not resume after closing preview")
		}
		windowing.SetDragData(nil)
		// Verify Stage camera navigation responds again after closing preview.
		winW, winH := float32(host.Window.Width()), float32(host.Window.Height())
		host.Window.Mouse.SetPosition(winW*0.5, winH*0.35, winW, winH)
		host.RunAfterFrames(4, func() {
			host.Window.Mouse.SetScroll(0, 2)
			host.RunAfterFrames(4, func() {
				camAfterNav := ed.StageView().Camera().Camera().Position()
				if camAfterNav == camBefore {
					fail("Stage camera navigation did not respond after closing preview")
				}
				markup.InspectDocument = previousInspect
				stage.Close()
				stage.Shutdown()
				ed.cleanup()
				os.Exit(0)
			})
		})
	}

	host.RunAfterFrames(6, runLandscape)
}
