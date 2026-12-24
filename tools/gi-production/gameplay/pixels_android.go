//go:build android && afterlight_session && surfacegi && afterlightpixels

package gameplay

import (
	"crypto/sha256"
	"fmt"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/logging"
	light "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	"kaijuengine.com/rendering"
)

func init() { verifyPixels = recordPixels }

// Hash the preceding submitted composite, before Android display composition.
// Include consecutive frames in the ordinary-material diagnostic so a
// periodic artifact cannot hide between reads 30 frames apart.
func recordPixels(host *engine.Host) {
	var first []byte
	ticks := []int{60, 90, 120}
	offset := 0
	if Route == "tour" {
		// Prepare runs in the bootstrap update. GalleryCamera.Start and the
		// desktop recordGallery callbacks are registered one update later.
		offset = 1
		ticks = nil
		for tick := 10; tick <= 372; tick++ {
			ticks = append(ticks, tick)
		}
	} else if Receiver == "temporal16" {
		ticks = []int{60, 61, 62, 63, 64, 65, 66, 67, 68, 69, 90, 120}
	}
	stream := sha256.New()
	for _, tick := range ticks {
		host.RunAfterFrames(tick+offset, func() {
			var pixels []byte
			var err error
			host.RunOnRenderThread(func(g *rendering.GPUDevice) {
				pixels, err = g.ScreenshotRGBA()
			})
			if err != nil || len(pixels) != 1280*720*4 {
				logging.ExtPlatformLogInfo(fmt.Sprintf("AFTERLIGHT_INVALID pixels tick=%d bytes=%d err=%v", tick, len(pixels), err))
				return
			}
			// Match the RGB24 display crop. Swapchain alpha is not displayed.
			for i := range 1280 * 720 {
				copy(pixels[i*3:i*3+3], pixels[i*4:i*4+3])
			}
			pixels = pixels[:1280*720*3]
			if Route == "tour" {
				var total uint64
				for _, code := range pixels {
					total += uint64(code)
				}
				line := tourPixelSample(host, tick, sha256.Sum256(pixels), total)
				logging.ExtPlatformLogInfo(line)
				fmt.Fprintln(stream, line)
				if tick == 372 {
					logging.ExtPlatformLogInfo(fmt.Sprintf("AFTERLIGHT_TOUR_END %s %x", sessionID, stream.Sum(nil)))
				}
				return
			}
			if first == nil {
				first = pixels
			} else {
				changed, peak := 0, 0
				x0, y0, x1, y1 := 1280, 720, -1, -1
				for i := 0; i < len(pixels); i += 3 {
					d := 0
					for j := range 3 {
						v := int(pixels[i+j]) - int(first[i+j])
						d = max(d, v, -v)
					}
					if d > 0 {
						x, y := (i/3)%1280, (i/3)/1280
						changed++
						peak = max(peak, d)
						x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
					}
				}
				logging.ExtPlatformLogInfo(fmt.Sprintf("AFTERLIGHT_DELTA %s tick=%d changed=%d peak=%d bounds=%d,%d,%d,%d",
					sessionID, tick, changed, peak, x0, y0, x1, y1))
			}
			digest := sha256.Sum256(pixels)
			view, _ := host.RenderViews.Default()
			logging.ExtPlatformLogInfo(fmt.Sprintf("AFTERLIGHT_PIXELS %s tick=%d rgb=%x mode=%s GI=%+v",
				sessionID, tick, digest, Mode, view.SurfaceGIStats()))
		})
	}
}

// The render-thread barrier has completed and the next gameplay update has
// not begun. Record the actual pose so a shifted or stationary run fails even
// if its image hashes are reproducible. No transforms or light settings change.
func tourPixelSample(host *engine.Host, tick int, rgb [32]byte, total uint64) string {
	camera := host.PrimaryCamera()
	view, _ := host.RenderViews.Default()
	eye := camera.Position()
	for _, id := range host.EntityIDs() {
		e := host.EntityById(id)
		if e == nil || e.Name() != "Track lamp" || !e.IsActive() {
			continue
		}
		for _, data := range e.NamedData("LightModule") {
			if lamp, ok := data.(*light.LightModule); ok {
				p := e.Transform.WorldPosition()
				return fmt.Sprintf("AFTERLIGHT_TOUR %s tick=%d mode=%s rgb=%x view=%x projection=%x eye=%g,%g,%g lamp=%g,%g,%g,%g sum=%d GI=%+v",
					sessionID, tick, Mode, rgb, sha256.Sum256([]byte(fmt.Sprint(camera.View()))),
					sha256.Sum256([]byte(fmt.Sprint(camera.Projection()))), eye[0], eye[1], eye[2],
					p[0], p[1], p[2], lamp.Data.Intensity, total, view.SurfaceGIStats())
			}
		}
	}
	return fmt.Sprintf("AFTERLIGHT_INVALID tour lamp tick=%d", tick)
}
