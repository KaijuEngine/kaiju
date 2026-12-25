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
	sequence := Route == "tour" || (Visible == "1" && Route == "door") || lampCheck
	if sequence {
		// Prepare runs in the bootstrap update. GalleryCamera.Start and the
		// desktop recordGallery callbacks are registered one update later.
		offset = 1
		ticks = nil
		last := 372
		if Route == "door" {
			last = 160
		} else if lampCheck {
			last = lampCheckFrames
		}
		for tick := 10; tick <= last; tick++ {
			ticks = append(ticks, tick)
		}
	} else if Receiver == "temporal16" || Receiver == "charts" {
		ticks = []int{60, 61, 62, 63, 64, 65, 66, 67, 68, 69, 90, 120}
	}
	stream := sha256.New()
	for _, tick := range ticks {
		host.RunAfterFrames(tick+offset, func() {
			var pixels []byte
			var err error
			var decision, visible string
			var depth, pipelines, replacements uint64
			host.RunOnRenderThread(func(g *rendering.GPUDevice) {
				if visibleDirections != 0 {
					visible = visibleSample(host, g, tick)
				}
				if Receiver == "charts" {
					depth, pipelines, replacements = g.OpaqueDepthFrames(), g.OpaqueReplacementCount(), g.OpaqueReplacementFrames()
				}
				if Stationary != "" || sessionOpaque != "" {
					decision = g.StationaryProof()
				}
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
			if sequence || Stationary != "" {
				var total uint64
				for _, code := range pixels {
					total += uint64(code)
				}
				var line string
				if visibleDirections != 0 {
					line = fmt.Sprintf("AFTERLIGHT_TOUR %s rgb=%x sum=%d archive=%s %s", sessionID, sha256.Sum256(pixels), total, chartCostArchive, visible)
				} else {
					line = tourPixelSample(host, tick, sha256.Sum256(pixels), total)
				}
				if Stationary != "" || decision != "" {
					line += fmt.Sprintf(" stationary=%s:%s:%s", Stationary, decision, chartCostArchive)
				}
				if sessionOpaque != "" || depth != 0 || pipelines != 0 || replacements != 0 {
					line += fmt.Sprintf(" opaque=%s:%d:%d:%d:%s", sessionOpaque, depth, pipelines, replacements, chartCostArchive)
				}
				logging.ExtPlatformLogInfo(line)
				fmt.Fprintln(stream, line)
				if tick == ticks[len(ticks)-1] {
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
			stats := view.SurfaceGIStats()
			if Receiver == "charts" {
				if useMaterialTexels() {
					m := host.Window.GpuInstance.PrimaryDevice().MaterialTexelStats()
					if !m.Enabled || m.ActiveGroups == 0 || m.ActiveSlots == 0 || m.Images == 0 || m.Headers == 0 || m.CapturedBytes == 0 || m.GPUBytes > 2<<20 || m.GPUBytes < m.CapturedBytes || m.Rejected != 0 || m.Invalidations != 0 {
						logging.ExtPlatformLogInfo(fmt.Sprintf("AFTERLIGHT_INVALID material texels %s tick=%d %+v", sessionID, tick, m))
						return
					}
					logging.ExtPlatformLogInfo(fmt.Sprintf("AFTERLIGHT_TEXELS %s tick=%d bytes=%d uploaded=%d images=%d slots=%d sampled=%d", sessionID, tick, m.GPUBytes, m.CapturedBytes, m.Images, m.ActiveSlots, m.ImageSlots))
				}
				if usePointShadows() {
					point := view.PointShadowStats()
					if point.Fallback != "" || point.Overflow != 0 || point.Invalid != 0 || point.Published != 1 || point.Faces != 6 || point.Bytes < 6*512*512*2 {
						logging.ExtPlatformLogInfo(fmt.Sprintf("AFTERLIGHT_INVALID point shadows %s tick=%d %+v", sessionID, tick, point))
						return
					}
					logging.ExtPlatformLogInfo(fmt.Sprintf("AFTERLIGHT_CUBE %s tick=%d faces=%d bytes=%d", sessionID, tick, point.Faces, point.Bytes))
				}
				// The host checks the exact face count independently from --scene.
				valid := stats.Faces > 0 && stats.Sites > 0 && stats.Skipped == 0 &&
					stats.Updates == 1 && stats.Fallback == ""
				if Mode == "off" {
					valid = stats == (rendering.SurfaceGIStats{})
				}
				if !valid {
					logging.ExtPlatformLogInfo(fmt.Sprintf("AFTERLIGHT_INVALID charts %s tick=%d GI=%+v", sessionID, tick, stats))
					return
				}
			}
			logging.ExtPlatformLogInfo(fmt.Sprintf("AFTERLIGHT_PIXELS %s tick=%d rgb=%x mode=%s GI=%+v",
				sessionID, tick, digest, Mode, stats))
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
				stats := view.SurfaceGIStats()
				line := fmt.Sprintf("AFTERLIGHT_TOUR %s tick=%d mode=%s rgb=%x view=%x projection=%x eye=%g,%g,%g lamp=%g,%g,%g,%g sum=%d GI=%+v",
					sessionID, tick, Mode, rgb, sha256.Sum256([]byte(fmt.Sprint(camera.View()))),
					sha256.Sum256([]byte(fmt.Sprint(camera.Projection()))), eye[0], eye[1], eye[2],
					p[0], p[1], p[2], lamp.Data.Intensity, total, stats)
				if Receiver == "charts" {
					valid := stats.Faces == ExpectedFaces && stats.Sites > 0 && stats.Skipped == 0 &&
						stats.Updates == 1 && stats.Fallback == ""
					if Mode == "off" {
						valid = stats == (rendering.SurfaceGIStats{})
					}
					if !valid {
						return fmt.Sprintf("AFTERLIGHT_INVALID charts %s tick=%d GI=%+v", sessionID, tick, stats)
					}
					point := view.PointShadowStats()
					want := 0
					if lamp.Data.Intensity > 0 {
						want = 1
					}
					// Blackout unpublishes the cube but retains its allocation.
					if !usePointShadows() || point.Fallback != "" || point.Overflow != 0 || point.Invalid != 0 ||
						point.Published != want || point.Faces != 6*want || point.Bytes < 6*512*512*2 {
						return fmt.Sprintf("AFTERLIGHT_INVALID point shadows %s tick=%d %+v", sessionID, tick, point)
					}
					m := host.Window.GpuInstance.PrimaryDevice().MaterialTexelStats()
					active := m.ActiveGroups > 0 && m.ActiveSlots > 0 && m.Images > 0 && m.Headers > 0 && m.CapturedBytes > 0 &&
						m.GPUBytes <= 2<<20 && m.GPUBytes >= m.CapturedBytes
					ordinary := m.ActiveGroups == 0 && m.ActiveSlots == 0 && m.Images == 0 && m.Headers == 0 && m.CapturedBytes == 0 &&
						m.ImageSlots > 0 && m.GPUBytes >= 64 && m.GPUBytes <= 65536
					if useMaterialTexels() != m.Enabled || (m.Enabled && !active) || (!m.Enabled && !ordinary) ||
						m.Rejected != 0 || m.Invalidations != 0 {
						return fmt.Sprintf("AFTERLIGHT_INVALID material texels %s tick=%d %+v", sessionID, tick, m)
					}
					line += fmt.Sprintf(" cube=%d,%d,%d mirror=%d,%d,%d,%d,%d,%d,%d",
						point.Published, point.Faces, point.Bytes, m.GPUBytes, m.CapturedBytes,
						m.Images, m.Headers, m.ActiveGroups, m.ActiveSlots, m.ImageSlots)
				}
				return line
			}
		}
	}
	return fmt.Sprintf("AFTERLIGHT_INVALID tour lamp tick=%d", tick)
}
