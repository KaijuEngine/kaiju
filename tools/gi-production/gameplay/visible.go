//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.

package gameplay

import (
	"crypto/sha256"
	"fmt"
	"os"
	"runtime"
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
	case "7":
		return rendering.SurfaceChartTransfer
	case "8":
		return rendering.SurfaceChartTransferFrozen
	case "9":
		return rendering.SurfaceChartVariable
	case "10":
		return rendering.SurfaceChartQuadrature
	case "18":
		return rendering.SurfaceChartExposedZero
	case "19":
		return rendering.SurfaceChartBinsZero
	case "20":
		if sessionID == "" && (os.Getenv("KAIJU_OPAQUE_DEPTH") != "1" || os.Getenv("AFTERLIGHT_STATIONARY_REUSE") != "1") {
			panic("relay lookup requires opaque depth and stationary reuse on both arms")
		}
		return rendering.SurfaceChartRelayZero
	case "11":
		return rendering.SurfaceChartShared
	case "21":
		return rendering.SurfaceChartIntervals
	case "22", "24", "26":
		if sessionID == "" && (os.Getenv("KAIJU_OPAQUE_DEPTH") != "1" || os.Getenv("KAIJU_OPAQUE_TILE") != "1" || os.Getenv("AFTERLIGHT_STATIONARY_REUSE") != "1") {
			panic("tile lighting requires opaque depth, input attachment and reuse")
		}
		if option == "26" {
			return rendering.SurfaceChartTileDemand
		}
		if option == "24" {
			return rendering.SurfaceChartTilePages
		}
		return rendering.SurfaceChartTile
	case "12", "13", "14", "15", "16", "17", "23", "25", "27":
		if runtime.GOOS != "windows" || sessionID != "" {
			panic("device transfer requires Windows")
		}
		if option == "13" {
			return rendering.SurfaceChartPieces
		}
		if option == "14" {
			return rendering.SurfaceChartPiecesZero
		}
		if option == "15" {
			return rendering.SurfaceChartExposed
		}
		if option == "16" {
			return rendering.SurfaceChartPackets
		}
		if option == "23" {
			return rendering.SurfaceChartDeviceIntervals
		}
		if option == "27" {
			return rendering.SurfaceChartBands
		}
		if option == "25" {
			return rendering.SurfaceChartFlux
		}
		if option == "17" {
			return rendering.SurfaceChartCompressed
		}
		return rendering.SurfaceChartDevice
	default:
		panic("invalid visible receiver")
	}
}

var visibleDirections int
var visibleTiming bool  // set only by a validated short timing session
var visibleCache string // recorded on both arms, including the disabled baseline

func visibleTimingMarker(proof string) string {
	if proof != "" {
		return visibleCache + " stationary=reuse:" + proof
	}
	return visibleCache
}

var visibleTransfer bool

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
	receiver := visibleReceiver()
	switch receiver {
	case rendering.SurfaceChartCache:
		visibleCache = " cache=zero"
	case rendering.SurfaceChartCacheFrozen:
		visibleCache = " cache=frozen"
	case rendering.SurfaceChartCacheVertex:
		visibleCache = " cache=vertex"
	case rendering.SurfaceChartCacheDirect:
		visibleCache = " cache=direct"
	case rendering.SurfaceChartTransfer:
		visibleCache, visibleTransfer = " transfer=7", true
	case rendering.SurfaceChartTransferFrozen:
		visibleCache, visibleTransfer = " transfer=8", true
	case rendering.SurfaceChartVariable:
		visibleCache, visibleTransfer = " transfer=9", true
	case rendering.SurfaceChartQuadrature:
		visibleCache, visibleTransfer = " transfer=10", true
	case rendering.SurfaceChartExposedZero:
		visibleCache, visibleTransfer = " transfer=18", true
	case rendering.SurfaceChartBinsZero:
		visibleCache, visibleTransfer = " transfer=19", true
	case rendering.SurfaceChartRelayZero:
		visibleCache, visibleTransfer = " transfer=20", true
	case rendering.SurfaceChartShared:
		visibleCache, visibleTransfer = " transfer=11", true
	case rendering.SurfaceChartIntervals:
		visibleCache, visibleTransfer = " transfer=21", true
	case rendering.SurfaceChartDeviceIntervals:
		visibleCache, visibleTransfer = " transfer=23", true
	case rendering.SurfaceChartBands:
		visibleCache, visibleTransfer = " transfer=27", true
	case rendering.SurfaceChartFlux:
		visibleCache, visibleTransfer = " transfer=25", true
	case rendering.SurfaceChartTileDemand:
		visibleCache, visibleTransfer = " transfer=26", true
	case rendering.SurfaceChartTilePages:
		visibleCache, visibleTransfer = " transfer=24", true
	case rendering.SurfaceChartTile:
		visibleCache, visibleTransfer = " transfer=22", true
	case rendering.SurfaceChartDevice:
		visibleCache, visibleTransfer = " transfer=12", true
	case rendering.SurfaceChartPieces:
		visibleCache, visibleTransfer = " transfer=13", true
	case rendering.SurfaceChartPiecesZero:
		visibleCache, visibleTransfer = " transfer=14", true
	case rendering.SurfaceChartExposed:
		visibleCache, visibleTransfer = " transfer=15", true
	case rendering.SurfaceChartPackets:
		visibleCache, visibleTransfer = " transfer=16", true
	case rendering.SurfaceChartCompressed:
		visibleCache, visibleTransfer = " transfer=17", true
	}
	// These operators have no frozen or mapped zero mode.
	liveOnly := receiver == rendering.SurfaceChartVariable || receiver == rendering.SurfaceChartQuadrature ||
		receiver == rendering.SurfaceChartShared || receiver == rendering.SurfaceChartDevice || receiver == rendering.SurfaceChartFlux || receiver == rendering.SurfaceChartBands ||
		receiver == rendering.SurfaceChartPieces || receiver == rendering.SurfaceChartExposed ||
		receiver == rendering.SurfaceChartPackets || receiver == rendering.SurfaceChartCompressed || receiver == rendering.SurfaceChartIntervals || receiver == rendering.SurfaceChartTile || receiver == rendering.SurfaceChartDeviceIntervals || receiver == rendering.SurfaceChartTilePages || receiver == rendering.SurfaceChartTileDemand
	if visibleCache != "" && (visibleDirections != 32 ||
		Mode == "live" && receiver != rendering.SurfaceChartTransfer && !liveOnly ||
		Mode == "lookup" && liveOnly) {
		panic("expected the 32 setting and a valid cache or transfer control")
	}
	lookup := Mode == "lookup" && visibleDirections == 32 &&
		(visibleTiming || Route == "tour" && (sessionID != "" || os.Getenv("AFTERLIGHT_CAPTURE") != ""))
	indirect := Mode == "indirect" && runtime.GOOS == "windows" && sessionID == "" && !visibleTiming &&
		os.Getenv("AFTERLIGHT_CAPTURE") != "" && visibleDirections == 32 &&
		(receiver == rendering.SurfaceChartDeviceIntervals || receiver == rendering.SurfaceChartFlux || receiver == rendering.SurfaceChartBands)
	if Visible != "1" || visibleDirections == 0 || (Mode != "off" && Mode != "live" && !lookup && !indirect) ||
		(Receiver != "charts" && Receiver != "spatial") || Subdivisions != "6" ||
		ChartCompute != "0" || os.Getenv("AFTERLIGHT_CHART_COMPUTE") == "1" ||
		(os.Getenv("AFTERLIGHT_STATIONARY_REUSE") == "1" && !visibleTransfer) ||
		os.Getenv("AFTERLIGHT_STATIONARY_PROOF") == "1" ||
		replacementEnabled() || pressureTest && startIntervalPeak == nil ||
		(os.Getenv("AFTERLIGHT_MEASURE") != "" && (!visibleTiming || sessionID != "")) ||
		(Measure != "" && (!visibleTiming || sessionID == "" || Measure != "log")) ||
		(visibleTiming && os.Getenv("AFTERLIGHT_CAPTURE") != "") ||
		(os.Getenv("AFTERLIGHT_SUSTAIN") != "" || Sustain != "") != (sampleVisibleLong != nil) {
		panic("visible GI requires ordinary PBR and a valid live, off or 32-direction lookup comparison")
	}
	Receiver = "charts"
	if sampleVisibleLong != nil && (!visibleTransfer || visibleDirections != 32 || longCache != visibleCache || longTexels != useMaterialTexels()) {
		panic("incorrect visible sustained selection")
	}
	if os.Getenv("AFTERLIGHT_CAPTURE") != "" {
		// Only the separate desktop capture already performing readback
		// invokes this callback. Normal play never synchronizes for evidence.
		reportChartCapture = func(g *rendering.GPUDevice, tick int) {
			line := visibleSample(host, g, tick)
			if proof := g.StationaryProof(); proof != "" {
				line += " stationary=reuse:" + proof + ":" + os.Getenv("AFTERLIGHT_COST_ARCHIVE")
			}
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
