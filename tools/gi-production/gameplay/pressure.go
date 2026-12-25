//go:build gipeak && surfacegi

package gameplay

import (
	"fmt"
	"os"
	"runtime"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/logging"
	"kaijuengine.com/rendering"
)

var pressureTest = runtime.GOOS != "android" && os.Getenv("AFTERLIGHT_PRESSURE") == "1"

// A gipeak build must never produce scored interval timings. Use the
// regular GalleryCamera.Start and the same 168 submitted frames as the
// old memory control, without any GPU query or image capture.
func init() {
	if runtime.GOOS != "windows" {
		return
	}
	id, transfer := os.Getenv("AFTERLIGHT_INTERVAL_PEAK"), os.Getenv("KAIJU_GI_REQUESTS")
	if id == "" && transfer != "23" && transfer != "25" && transfer != "27" {
		return
	}
	archive, exe := os.Getenv("AFTERLIGHT_COST_ARCHIVE"), os.Getenv("AFTERLIGHT_COST_EXE")
	if !longHex(id, 16) || !longHex(exe, 64) || !longHex(archive, 64) ||
		(transfer != "23" && transfer != "25" && transfer != "27") || os.Getenv("KAIJU_GI_VISIBLE") != "1" ||
		os.Getenv("AFTERLIGHT_RECEIVER") != "charts" || os.Getenv("AFTERLIGHT_STATIONARY_REUSE") != "1" ||
		os.Getenv("AFTERLIGHT_RESOLUTION") != "1280x720" || os.Getenv("AFTERLIGHT_POINT_SHADOWS") != "1" ||
		os.Getenv("AFTERLIGHT_MEASURE") != "" || os.Getenv("AFTERLIGHT_SUSTAIN") != "" ||
		os.Getenv("AFTERLIGHT_CAPTURE") != "" || os.Getenv("AFTERLIGHT_SAMPLER") != "" ||
		os.Getenv("AFTERLIGHT_VISIBLE_COST") != "" || os.Getenv("AFTERLIGHT_VISIBLE_LONG") != "" ||
		os.Getenv("AFTERLIGHT_CHART_COST") != "" || os.Getenv("KAIJU_GPU_STATS") == "1" {
		panic("invalid interval peak diagnostic")
	}
	fmt.Fprintf(os.Stderr, "AFTERLIGHT_WINDOWS_PEAK %s %s %s\n", id, exe, archive)
	requestIntervalPeak(id, archive, transfer)
}

func requestIntervalPeak(id, archive, transfer string) {
	desktopReplay, fixedStep = true, true
	startIntervalPeak = func(host *engine.Host) {
		route := Route
		if pressureTest {
			if route != "door" {
				panic("pressure requires the partition")
			}
			route = "pressure"
		}
		if (Route != "tour" && Route != "door") || Mode != "live" ||
			visibleCache != " transfer="+transfer || !visibleTransfer || visibleTiming ||
			Measure != "" || Sustain != "" || !usePointShadows() {
			panic("incorrect interval peak selection")
		}
		emit := func(line string) {
			if runtime.GOOS == "android" {
				logging.ExtPlatformLogInfo(line)
			} else {
				fmt.Fprintln(os.Stderr, line)
			}
		}
		emit(fmt.Sprintf("AFTERLIGHT_INTERVAL_PEAK %s route=%s transfer=%s faces=%d texels=%t archive=%s", id, route, transfer, ExpectedFaces, useMaterialTexels(), archive))
		host.RunAfterFrames(168, func() {
			view, _ := host.RenderViews.Default()
			var w, h int
			host.RunOnRenderThread(func(g *rendering.GPUDevice) { w, h = g.SceneRasterSize(view) })
			emit(fmt.Sprintf("AFTERLIGHT_INTERVAL_DONE %s raster=%dx%d", id, w, h))
			host.Close()
		})
	}
}
