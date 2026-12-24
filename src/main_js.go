// Copyright (c) 2015-present Brent Farris. MIT License.

package main

import (
	"kaijuengine.com/bootstrap"
	"kaijuengine.com/engine"
	_ "kaijuengine.com/engine/ui/markup/css/properties"
	_ "kaijuengine.com/engine_entity_data/content_id"
)

// Preserve game launch flags and registrations without importing the native
// test registry, schema generators or profiling commands into browser games.
func prepareLaunch() bool {
	engine.LoadLaunchParams()
	return true
}

func _main(platformState any) error {
	return bootstrap.Main(getGame(), platformState)
}
