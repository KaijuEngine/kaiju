//go:build uniformmaps

package gameplay

import (
	"fmt"
	"os"

	"kaijuengine.com/engine/systems/logging"
	"kaijuengine.com/rendering"
)

func init() {
	reportSceneCounters = func(samples []rendering.GPUFrameTiming) {
		free := 0
		for i := range samples {
			free += samples[i].SelectionFreeScenes
		}
		line := fmt.Sprintf("AFTERLIGHT_SCENES frames=%d selection_free=%d", len(samples), free)
		if Measure == "log" {
			logging.ExtPlatformLogInfo(line)
		} else {
			fmt.Fprintln(os.Stderr, line)
		}
	}
}
