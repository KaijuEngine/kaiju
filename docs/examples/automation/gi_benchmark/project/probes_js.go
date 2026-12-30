package bench

import "syscall/js"

func init() {
	configureRun = func(r *Route) {
		if js.Global().Get("location").Get("search").String() == "?sustain" {
			// Eighteen laps, with no intervening warmup or sampling switches.
			frames = 18 * routeFrames
			r.Repeats = 1
			modes = []mode{{"auto", webSampling("auto")}}
			return
		}
		modes = []mode{{"no-sample", probeMode(true, true)}, {"auto", webSampling("auto")}, {"pixel", webSampling("pixel")}, {"vertex", webSampling("vertex")}, {"live", probeMode(false, false)}}
	}
}
