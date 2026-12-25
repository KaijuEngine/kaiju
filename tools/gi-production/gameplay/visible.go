//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.

package gameplay

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strconv"

	"kaijuengine.com/engine"
	light "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	"kaijuengine.com/rendering"
)

// Only this explicit selection changes the old off / frozen zero / frozen
// placement controls. The linker sets both strings on Android.
var Visible = "0"
var VisibleRays = "32"
var PrimitiveRequests = "0"

func visibleReceiver() rendering.SurfaceChartCheck {
	option := PrimitiveRequests
	if selected := os.Getenv("KAIJU_GI_REQUESTS"); sessionID == "" && selected != "" {
		option = selected
	}
	switch option {
	case "0":
		return rendering.SurfaceChartVisible
	case "1":
		return rendering.SurfaceChartRequests
	case "2":
		return rendering.SurfaceChartFiltered
	case "3":
		return rendering.SurfaceChartCache
	case "4":
		return rendering.SurfaceChartCacheFrozen
	case "5":
		return rendering.SurfaceChartCacheVertex
	case "6":
		return rendering.SurfaceChartCacheDirect
	default:
		panic("invalid visible receiver")
	}
}

var visibleDirections int
var visibleTiming bool  // set only by a validated short timing session
var visibleCache string // recorded on both arms, including the disabled baseline

func visibleRayCount(text string) int {
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 || n > 64 || strconv.Itoa(n) != text {
		return 0
	}
	return n
}

func prepareVisible(host *engine.Host) {
	// Android sessions are locked to the asserted APK and launch token.
	if selected := os.Getenv("KAIJU_GI_VISIBLE"); sessionID == "" && selected != "" {
		Visible = selected
	}
	if Visible == "0" {
		return
	}
	if rays := os.Getenv("KAIJU_GI_VISIBLE_RAYS"); sessionID == "" && rays != "" {
		VisibleRays = rays
	}
	visibleDirections = visibleRayCount(VisibleRays)
	switch visibleReceiver() {
	case rendering.SurfaceChartCache:
		visibleCache = " cache=zero"
	case rendering.SurfaceChartCacheFrozen:
		visibleCache = " cache=frozen"
	case rendering.SurfaceChartCacheVertex:
		visibleCache = " cache=vertex"
	case rendering.SurfaceChartCacheDirect:
		visibleCache = " cache=direct"
	}
	if visibleCache != "" && (visibleDirections != 32 || Mode == "live") {
		panic("surface cache comparison requires off or lookup with the 32-direction control setting")
	}
	lookup := Mode == "lookup" && visibleDirections == 32 &&
		(visibleTiming || Route == "tour" && (sessionID != "" || os.Getenv("AFTERLIGHT_CAPTURE") != ""))
	if Visible != "1" || visibleDirections == 0 || (Mode != "off" && Mode != "live" && !lookup) ||
		(Receiver != "charts" && Receiver != "spatial") || Subdivisions != "6" ||
		ChartCompute != "0" || os.Getenv("AFTERLIGHT_CHART_COMPUTE") == "1" ||
		os.Getenv("AFTERLIGHT_STATIONARY_REUSE") == "1" || os.Getenv("AFTERLIGHT_STATIONARY_PROOF") == "1" ||
		replacementEnabled() || pressureTest ||
		(os.Getenv("AFTERLIGHT_MEASURE") != "" && (!visibleTiming || sessionID != "")) ||
		(Measure != "" && (!visibleTiming || sessionID == "" || Measure != "log")) ||
		(visibleTiming && os.Getenv("AFTERLIGHT_CAPTURE") != "") || os.Getenv("AFTERLIGHT_SUSTAIN") != "" || Sustain != "" {
		panic("visible GI requires ordinary PBR and a valid live, off or 32-direction lookup comparison")
	}
	Receiver = "charts"
	if os.Getenv("AFTERLIGHT_CAPTURE") != "" {
		// Only the separate desktop capture already performing readback
		// invokes this callback. Normal play never synchronizes for evidence.
		reportChartCapture = func(g *rendering.GPUDevice, tick int) {
			line := visibleSample(host, g, tick)
			depth, pipelines, replacements := g.OpaqueDepthFrames(), g.OpaqueReplacementCount(), g.OpaqueReplacementFrames()
			if os.Getenv("KAIJU_OPAQUE_DEPTH") == "1" || depth != 0 || pipelines != 0 || replacements != 0 {
				line += fmt.Sprintf(" opaque=depth:%d:%d:%d:%s", depth, pipelines, replacements, os.Getenv("AFTERLIGHT_COST_ARCHIVE"))
			}
			fmt.Fprintln(os.Stderr, "AFTERLIGHT_VISIBLE "+line)
		}
	}
}

// Read the same submitted frame as the RGB digest. Preserve raw renderer
// failures in the log so replay can explain an invalid arm.
func visibleSample(host *engine.Host, g *rendering.GPUDevice, tick int) string {
	camera := host.PrimaryCamera()
	view, _ := host.RenderViews.Default()
	w, h := g.SceneRasterSize(view)
	eye := camera.Position()
	for _, id := range host.EntityIDs() {
		e := host.EntityById(id)
		if e == nil || e.Name() != "Track lamp" || !e.IsActive() {
			continue
		}
		for _, data := range e.NamedData("LightModule") {
			if lamp, ok := data.(*light.LightModule); ok {
				p := e.Transform.WorldPosition()
				return fmt.Sprintf("tick=%d mode=%s route=%s rays=%d faces=%d raster=%dx%d geometry=%s shadows=%t texels=%t view=%x projection=%x eye=%g,%g,%g lamp=%g,%g,%g,%g cube=%+v mirror=%+v GI=%+v",
					tick, Mode, Route, visibleDirections, ExpectedFaces, w, h, view.GeometryView(), usePointShadows(), useMaterialTexels(),
					sha256.Sum256([]byte(fmt.Sprint(camera.View()))), sha256.Sum256([]byte(fmt.Sprint(camera.Projection()))),
					eye[0], eye[1], eye[2], p[0], p[1], p[2], lamp.Data.Intensity,
					view.PointShadowStats(), g.MaterialTexelStats(), view.SurfaceGIStats()) + visibleCache
			}
		}
	}
	return fmt.Sprintf("tick=%d missing Track lamp", tick)
}
