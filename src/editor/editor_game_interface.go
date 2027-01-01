/******************************************************************************/
/* editor_plugins.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor

import (
	"bytes"
	"image/png"
	"log/slog"
	"reflect"
	"strconv"

	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/internal/updater"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/systems/console"
	"kaijuengine.com/engine/systems/crashreport"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

// EditorGame satisfies [bootstrap.GameInterface] and will allow the engine to
// bootstrap the editor (as it would a game).
type EditorGame struct {
	settings editor_settings.Settings
}

// NewEditorGame loads preferences before bootstrap creates the first window.
// Never set KAIJU_RENDERER here, as Play inherits the editor's environment.
func NewEditorGame() *EditorGame {
	g := &EditorGame{}
	if err := g.settings.Load(); err != nil {
		slog.Error("failed to load the settings for the editor", "error", err)
		g.settings.EditorRenderer = rendering.BackendVulkan
	}
	rendering.SetDefaultBackend(g.settings.EditorRenderer)
	return g
}

func (*EditorGame) CrashReporting() crashreport.Config {
	if updater.Trial() || pendingPluginTrial != nil {
		return crashreport.Config{}
	}
	return editorCrashConfig()
}
func editorCrashConfig() crashreport.Config {
	return crashreport.Config{Destination: crashreport.GitHub, Target: "KaijuEngine/kaiju",
		Version: strconv.FormatFloat(EditorVersion, 'f', -1, 64), Hardware: true, Logs: true, Debug: true, Restart: true}
}

// Lighting profiles can change after the editor has opened its device.
func (*EditorGame) RayTracingPreview() bool { return true }

func (*EditorGame) AutomaticWindowScaling() bool { return true }

func (*EditorGame) PluginRegistry() []reflect.Type {
	defer tracing.NewRegion("EditorGame.PluginRegistry").End()
	return []reflect.Type{}
}

func (*EditorGame) ContentDatabase() (assets.Database, error) {
	return &editor_embedded_content.EditorContent{}, nil
}

func (g *EditorGame) Launch(host *engine.Host) {
	defer tracing.NewRegion("EditorGame.Launch").End()
	ed := &Editor{
		host:                   host,
		settings:               g.settings,
		sessionDisabledPlugins: map[string]struct{}{},
	}
	host.SetGame(ed)
	host.Window.Navigation.Mode = func() windowing.ScrollMode { return windowing.ScrollMode(ed.settings.TouchpadMode) }
	host.NormalizeDecimalInput = true
	ed.initMessages()
	host.FontCache().SetFallbackFaces(rendering.FontRegular, rendering.FontMono)
	ed.initializeActions()
	ed.translateActions()
	ed.initializeMCP()
	if pendingPluginTrial != nil {
		ed.pluginTrial, pendingPluginTrial = pendingPluginTrial, nil
		ed.buildJobs.publish(ed.pluginTrial.job())
	}
	// goroutine
	go func() {
		data, err := host.AssetDatabase().Read("kaiju-icon.png")
		if err != nil {
			slog.Error("failed to read the editor application icon", "error", err)
			return
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			slog.Error("failed to decode the application icon file", "error", err)
			return
		}
		host.RunOnMainThread(func() {
			host.Window.SetIcon(img)
		})
	}()
	ed.UpdateSettings()
	if !autoTestEnabled() {
		ed.refreshTaskbar("")
	}
	ed.logging.Initialize(host, host.LogStream)
	ed.history.Initialize(512)
	ed.contentPreviewer.Initialize(ed)
	ed.earlyLoadUI()
	// Wait 2 frames to blur so the UI is updated properly before being disabled
	host.RunAfterFrames(2, func() {
		ed.BlurInterface()
		if ed.pluginTrial != nil {
			// The staged build is verified by digest. In recovery the source
			// is intentionally newer than the restored executable.
			ed.openProject(ed.pluginTrial.Project, nil)
			return
		}
		if updater.Trial() {
			ed.launchTrial()
			return
		}
		if autoTestEnabled() {
			// Auto-test mode: create a temporary test project automatically
			ed.createProject("AutoTest", "autotestproject", "", nil)
			return
		}
		// validateCompiledPlugins inspects plugin.json vs the compiled-in
		// editorPluginRegistry. On match it invokes the onResolved callback
		// (newProjectOverlay) synchronously; on mismatch it shows a modal
		// that owns the resolution flow and calls onResolved itself.
		ed.validateCompiledPlugins(func() {
			if path := engine.LaunchParams.OpenProject; path != "" {
				ed.openProject(path, nil)
				return
			}
			ed.newProjectOverlay()
		})
	})
	console.For(host).OnOpen.Add(func() { ed.BlurInterface() })
	console.For(host).OnClose.Add(func() { ed.FocusInterface() })
}
