//go:build !js

/******************************************************************************/
/* main.std.go                                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package main

import (
	"encoding/json"
	"fmt"
	"os"

	"kaijuengine.com/bootstrap"
	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/component_schema/go_binding"
	_ "kaijuengine.com/engine/ui/markup/css/properties" // Run init functions
	_ "kaijuengine.com/engine_entity_data/content_id"   // Run the content id init
	"kaijuengine.com/integration_testing"
	"kaijuengine.com/platform/profiler"
	"kaijuengine.com/plugins"
)

// Run before any platform event loop or game setup. A separate output file
// keeps package initialization logs out of the editor's JSON response.
func prepareLaunch() bool {
	engine.LoadLaunchParams()
	if engine.LaunchParams.Generate != "schema" {
		return true
	}
	if err := generateSchema(engine.LaunchParams.SchemaOutput); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	return false
}

func generateSchema(path string) error {
	components, err := go_binding.CompiledSchemas()
	if err != nil {
		return err
	}
	if path == "" {
		return json.NewEncoder(os.Stdout).Encode(components)
	}
	data, err := json.Marshal(components)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

func _main(platformState any) error {
	if engine.LaunchParams.Win32Test {
		integration_testing.RunWindowOnlyTest()
		return nil
	}
	var game bootstrap.GameInterface
	if (build.Debug || build.RendererBenchmark) && engine.LaunchParams.IntegrationTest != "" {
		var err error
		game, err = integration_testing.IntegrationTestGame(engine.LaunchParams.IntegrationTest)
		if err != nil {
			panic(err)
		}
	} else {
		game = getGame()
	}
	if engine.LaunchParams.Generate != "" {
		switch engine.LaunchParams.Generate {
		case "pluginapi":
			plugins.GamePluginRegistry = append(plugins.GamePluginRegistry, game.PluginRegistry()...)
			plugins.RegenerateAPI()
		}
		return nil
	}
	if engine.LaunchParams.Trace {
		profiler.StartTrace()
		defer profiler.StopTrace()
	}
	if engine.LaunchParams.RecordPGO {
		profiler.StartPGOProfiler()
	}
	err := bootstrap.Main(game, platformState)
	if engine.LaunchParams.RecordPGO {
		profiler.StopPGOProfiler()
	}
	profiler.CleanupProfiler()
	return err
}
