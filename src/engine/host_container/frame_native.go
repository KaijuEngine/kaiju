//go:build !js

package host_container

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/platform/chrono"
)

type platformFrames struct{}

func (*platformFrames) init(*engine.Host)                              {}
func (*platformFrames) next(clock *chrono.HighResolutionTimer) float64 { return clock.Stop() }
func (*platformFrames) close()                                         {}
