//go:build !masterServer

/******************************************************************************/
/* bootstrap_game.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package bootstrap

import (
	"cmp"
	"encoding/json"
	"fmt"
	"log/slog"
	"runtime"
	"time"

	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/display"
	"kaijuengine.com/engine/host_container"
	"kaijuengine.com/engine/systems/crashreport"
	"kaijuengine.com/engine/systems/logging"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/plugins"
	"kaijuengine.com/rendering/textures"
	"kaijuengine.com/tools/html_preview"
)

var containerCleanedUp, hostCleanedUp, windowCleanedUp bool

type initialWindow struct {
	title               string
	width, height, x, y int
}

func gameWindow(game GameInterface) initialWindow {
	win, _ := windowRequest(game)
	return win
}

func windowRequest(game GameInterface) (initialWindow, display.Size) {
	win := initialWindow{title: build.Title.String(), x: -1, y: -1}
	if p, ok := game.(WindowTitleProvider); ok {
		win.title = cmp.Or(p.WindowTitle(), win.title)
	}
	if p, ok := game.(WindowGeometryProvider); ok {
		win.width, win.height, win.x, win.y = p.WindowGeometry()
	}
	requested := display.Size{Width: win.width, Height: win.height}
	if win.width <= 0 {
		win.width = engine.DefaultWindowWidth
	}
	if win.height <= 0 {
		win.height = engine.DefaultWindowHeight
	}
	return win, requested
}

func bootstrapLoop(logStream *logging.LogStream, game GameInterface, platformState any) error {
	crashreport.Breadcrumb("Opening content database")
	adb, err := game.ContentDatabase()
	if err != nil {
		slog.Error("failed to start the game, could not access the content database")
		return err
	}
	win, requested := windowRequest(game)
	container := host_container.New(win.title, logStream, adb)
	if adb.Exists(textures.ProjectPPUKey) {
		raw, err := adb.Read(textures.ProjectPPUKey)
		if err != nil {
			return err
		}
		var ppu float32
		if err = json.Unmarshal(raw, &ppu); err != nil {
			return err
		}
		if !textures.ValidPPU(ppu) {
			return fmt.Errorf("invalid project pixels per unit: %v", ppu)
		}
		container.Host.SetPixelsPerUnit(ppu)
	}
	if runtime.GOOS != "android" && runtime.GOOS != "ios" && adb.Exists(display.AssetKey) {
		raw, err := adb.Read(display.AssetKey)
		if err != nil {
			return err
		}
		var settings display.Settings
		if err = json.Unmarshal(raw, &settings); err != nil {
			return err
		}
		config, err := settings.Parse()
		if err != nil {
			return err
		}
		container.Host.GameDisplay = &windowing.GameDisplay{Config: config, Code: requested}
	}
	if preview, ok := game.(interface{ RayTracingPreview() bool }); ok {
		container.Host.RayTracingPreview = preview.RayTracingPreview()
	}
	if p, ok := game.(WindowScalingProvider); ok {
		container.Host.AutomaticWindowScaling = p.AutomaticWindowScaling()
	}
	container.RunFunction(func() {
		container.Host.Window.EnableRawMouseInput()
		initExternalGameService()
		initExternalGameServiceRuntime(container.Host)
		if build.Ai_driver {
			startAIDriver(container.Host)
		}
		container.Host.PrimaryCamera().SetPosition(matrix.Vec3{0, 0, 5})
		if build.Debug && container.Host.Window.GpuInstance.PrimaryDevice().SupportsUI() {
			profiler.SetupConsole(container.Host)
			html_preview.SetupConsole(container.Host)
		}
		plugins.GamePluginRegistry = append(plugins.GamePluginRegistry, game.PluginRegistry()...)
		crashreport.Breadcrumb("Launching application")
		game.Launch(container.Host)
		crashreport.Breadcrumb("Launch complete")
		if build.Debug {
			runtime.AddCleanup(container, func(s struct{}) { containerCleanedUp = true }, struct{}{})
			runtime.AddCleanup(container.Host, func(s struct{}) { hostCleanedUp = true }, struct{}{})
			runtime.AddCleanup(container.Host.Window, func(s struct{}) { windowCleanedUp = true }, struct{}{})
		}
	})
	// Run owns the window thread through teardown. Its return also covers
	// initialization failures, which never produce a first frame or Host.Done.
	defer terminateExternalGameService()
	return container.Run(win.width, win.height, win.x, win.y, platformState)
}

func bootstrapInternal(logStream *logging.LogStream, game GameInterface, platformState any) error {
	params := engine.LaunchParams
	if runtime.GOOS != "js" && params.IntegrationTest == "" && !params.AutoTest && !build.Ai_driver {
		c, title := crashreport.Game, build.Title.String()
		if editor, ok := game.(interface{ CrashReporting() crashreport.Config }); build.Editor && ok {
			c = editor.CrashReporting()
			title = "Kaiju Editor"
		}
		if !build.Debug || c.Debug {
			if err := crashreport.Start(c, title); err != nil {
				slog.Warn("Crash reporter unavailable", "error", err)
			}
		}
	}
	if err := bootstrapLoop(logStream, game, platformState); err != nil {
		crashreport.Failure("Engine startup failed")
		return err
	}
	if waitForCleanup {
		runtime.GC()
		for !containerCleanedUp {
			println("Waiting for container cleanup...")
			time.Sleep(time.Second * 1)
			runtime.GC()
		}
		for !hostCleanedUp {
			println("Waiting for host cleanup...")
			time.Sleep(time.Second * 1)
			runtime.GC()
		}
		for !windowCleanedUp {
			println("Waiting for window cleanup...")
			time.Sleep(time.Second * 1)
			runtime.GC()
		}
	}
	return nil
}
