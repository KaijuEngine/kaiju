//go:build android && afterlight_session && surfacegi && afterlightpixels

package gameplay

import (
	"crypto/sha256"
	"fmt"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/logging"
	"kaijuengine.com/rendering"
)

func init() { verifyPixels = recordPixels }

// Hash the preceding submitted composite, before Android display composition.
// The idle route holds both camera and lamp still across the three reads.
func recordPixels(host *engine.Host) {
	var first []byte
	for _, tick := range []int{60, 90, 120} {
		host.RunAfterFrames(tick, func() {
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
