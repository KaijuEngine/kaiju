/******************************************************************************/
/* game_interface.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package bootstrap

import (
	"reflect"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/display"
)

// GameInterface is the primary interface to implement in order to bootstrap
// a game/application.
type GameInterface interface {
	// Launch is used to bootstrap a game, the game should fill out this
	// function's details to initialize itself. No updates are provided by the
	// engine, so it is on the the implementing code to take care of registering
	// any udpates with the supplied host.
	Launch(*engine.Host)

	// PluginRegistry is used to expose types to be exported for use in Lua.
	// Any type returned here will have it's members and functions mapped to
	// be called by Lua. You can run the engine with the command line argument
	// "generate=pluginapi" to dump a Lua API file and ensure your exposed
	// types have been correctly inserted.
	PluginRegistry() []reflect.Type

	// ContentDatabase must return the database interface for the engine to use
	// when it is trying to access content. You can use exsiting types that
	// implement [assets.Database], or you can create your own.
	ContentDatabase() (assets.Database, error)
}

// WindowGeometryProvider lets a [GameInterface] request an initial desktop
// window size and position before Launch. Each non-positive dimension uses
// the engine default. A negative coordinate centers only that axis.
type WindowGeometryProvider interface {
	WindowGeometry() (width, height, x, y int)
}

// WindowScalingProvider opts into desktop window scaling and Android
// density-aware UI. Positions, input and Window.SetSize remain in pixels.
type WindowScalingProvider interface {
	AutomaticWindowScaling() bool
}

// AndroidRenderProvider overrides the project's Android Vulkan raster scale
// before GPU initialization. Use 25 through 100 percent, or 0 for native.
type AndroidRenderProvider interface {
	AndroidRenderPercent() int
}

// PresentModeProvider optionally supplies the game's saved setting before
// GPU initialization. Games without this method start in Auto.
type PresentModeProvider interface {
	InitialPresentMode() display.PresentMode
}

// WindowTitleProvider lets a [GameInterface] specify its initial window title
// and, on X11, application class. An empty title uses the build title.
type WindowTitleProvider interface {
	WindowTitle() string
}
