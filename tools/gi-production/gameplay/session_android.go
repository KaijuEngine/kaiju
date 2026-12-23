//go:build android && afterlight_session && surfacegi

package gameplay

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/logging"
	"kaijuengine.com/platform/filesystem"
	"kaijuengine.com/rendering"
)

// Only marked test packages can select a diagnostic receiver.
var sessionDiagnostic string
var sessionBuild string

// Only the afterlightpixels diagnostic build registers this readback.
var verifyPixels func(*engine.Host)

// NativeActivity writes exactly one request to app-private storage before
// spawning AndroidMain. Read it before mesh uploads or any simulation ticks.
func loadSession(host *engine.Host) {
	root, err := filesystem.GameDirectory()
	if err == nil {
		var raw []byte
		raw, err = os.ReadFile(filepath.Join(root, "afterlight-launch"))
		if err == nil {
			pid, rest, _ := strings.Cut(string(raw), "\n")
			size, request, found := strings.Cut(rest, "\n")
			if found && pid == strconv.Itoa(os.Getpid()) && (size == "native" || size == "720p") && applySession(request) {
				logging.ExtPlatformLogInfo("AFTERLIGHT_SESSION " + request)
				if Receiver == "filtered" || Receiver == "published" {
					logging.ExtPlatformLogInfo("AFTERLIGHT_DIAGNOSTIC " + Receiver + " " + sessionID)
					if Receiver == "published" {
						logging.ExtPlatformLogInfo("AFTERLIGHT_BUILD " + sessionBuild + " " + sessionID)
					}
					if verifyPixels != nil && size == "720p" && Route == "idle" && Measure == "" && Sustain == "" {
						fixedStep = true
						verifyPixels(host)
					}
				}
				host.RunAfterFrames(12, func() {
					w, h := host.Window.Width(), host.Window.Height()
					view, _ := host.RenderViews.Default()
					var rw, rh int
					host.RunOnRenderThread(func(g *rendering.GPUDevice) { rw, rh = g.SceneRasterSize(view) })
					logging.ExtPlatformLogInfo(fmt.Sprintf("AFTERLIGHT_VIEW %s size=%dx%d raster=%dx%d", size, w, h, rw, rh))
					if size == "720p" && (w != 1280 || h != 720 || rw != 1280 || rh != 720) {
						logging.ExtPlatformLogInfo("AFTERLIGHT_INVALID size")
						host.Close()
					}
				})
				return
			}
		}
	}
	Mode, Measure, Sustain = "off", "", ""
	logging.ExtPlatformLogInfo("AFTERLIGHT_INVALID launch")
	host.Close()
}

func applySession(request string) bool {
	parts := strings.Split(request, ":")
	if len(parts) != 6 {
		return false
	}
	action, mode, route, receiver, subdiv, id := parts[0], parts[1], parts[2], parts[3], parts[4], parts[5]
	if !slices.Contains([]string{"play", "short", "long"}, action) ||
		!slices.Contains([]string{"off", "lookup", "live", "shared", "indirect", "shared-indirect"}, mode) ||
		!slices.Contains([]string{"tour", "idle", "lamp", "vault"}, route) ||
		!slices.Contains([]string{"spatial", "lattice", "adaptive", "filtered", "published"}, receiver) ||
		(sessionDiagnostic == "published" && receiver != "published") ||
		(receiver == "published" && (sessionDiagnostic != "published" || !strings.HasPrefix(sessionBuild, "session-published-") ||
			subdiv != "6" || !slices.Contains([]string{"off", "lookup", "shared"}, mode))) ||
		(receiver == "filtered" && (sessionDiagnostic != "filtered" || action == "long" ||
			subdiv != "6" || !slices.Contains([]string{"off", "lookup", "live", "shared"}, mode))) ||
		(subdiv != "6" && subdiv != "13") || (receiver == "adaptive" && subdiv != "6") ||
		(action == "long" && (route != "tour" || (mode != "off" && mode != "shared"))) ||
		len(id) != 16 || strings.Trim(id, "0123456789abcdef") != "" {
		return false
	}
	Mode, Route, Receiver, Subdivisions = mode, route, receiver, subdiv
	fixedStep, Measure, Sustain = action != "play", "", ""
	switch action {
	case "short":
		Measure = "log"
	case "long":
		Sustain = "log"
	}
	sessionID = id
	return true
}
