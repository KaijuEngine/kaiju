// Command gimeasure writes reproducible GI lab measurements to stdout.
package main

import (
	"flag"
	"fmt"
	"os"

	"kaijuengine.com/integration_testing/gilab"
)

func main() {
	suite := flag.String("suite", "all", "all, convergence, response, replay or scaling")
	adaptive := flag.Bool("adaptive", false, "use Experiment 3 adaptive sampling and history invalidation")
	spatial := flag.Bool("spatial", false, "use Experiment 5 spatial sampling with adaptive history")
	predictive := flag.Bool("predictive", false, "use Experiment 6 predictive light transport with spatial sampling")
	selective := flag.Bool("selective", false, "use Experiment 7 selective prediction")
	direct := flag.Bool("direct", false, "use Experiment 8 selective direct-light evaluation")
	pipeline := flag.Bool("pipeline", false, "use Experiment 9 transport pipeline")
	hold := flag.Bool("hold", false, "use the Experiment 11 lightweight control for settled tiles")
	events := flag.Bool("events", false, "use Experiment 11 event-driven light transport")
	uniform := flag.Bool("uniform", false, "stagger fresh rays uniformly during lamp motion")
	ranked := flag.Bool("ranked", false, "use Experiment 12 importance-ranked event scheduling")
	speed := flag.Bool("speed", false, "shorten Hold history based on lamp speed")
	temporal := flag.Bool("temporal", false, "use Experiment 13 predictive temporal reconstruction")
	confidence := flag.Bool("confidence", false, "use Experiment 14 confidence-weighted predictive reconstruction")
	localized := flag.Bool("localized", false, "use Experiment 15 spatially localized predictive light transport")
	guided := flag.Bool("guided", false, "use Experiment 16 confidence-guided regional propagation")
	visibility := flag.Bool(gilab.SolverV1, false, "use Experiment 17 visibility-aware predictive light transport")
	flag.BoolVar(visibility, "v1", false, "use the frozen first-generation solver ("+gilab.SolverV1+")")
	correction := flag.Bool("correction", false, "use Experiment 18 selective transport correction")
	recovery := flag.Bool("recovery", false, "use Experiment 19 motion-aware history recovery")
	simplified := flag.Bool("simplified", false, "use Experiment 20 simplified reconstruction")
	bounds := flag.String("bounds", "auto", "direct brightness bounds during relighting: auto, on or off")
	traversal := flag.String("traversal", "auto", "auto, scalar or packed BVH intersection tests")
	flag.Parse()
	selected := 0
	for _, mode := range []bool{*pipeline, *hold, *events, *uniform, *ranked, *speed, *temporal, *confidence, *localized, *guided, *visibility, *correction, *recovery, *simplified} {
		if mode {
			selected++
		}
	}
	if selected > 1 {
		fmt.Fprintln(os.Stderr, "select just one of -pipeline, -hold, -events, -uniform, -ranked, -speed, -temporal, -confidence, -localized, -guided, -visibility, -correction, -recovery and -simplified")
		os.Exit(2)
	}
	err := gilab.MeasureWithOptions(os.Stdout, *suite, gilab.MeasureOptions{
		Adaptive: *adaptive, Spatial: *spatial, Predictive: *predictive, Selective: *selective,
		Direct: *direct, Pipeline: *pipeline, Hold: *hold, Events: *events, Ranked: *ranked, Uniform: *uniform,
		Speed: *speed, Temporal: *temporal, Confidence: *confidence, Localized: *localized, Guided: *guided, Visibility: *visibility, Correction: *correction, Recovery: *recovery, Simplified: *simplified,
		Traversal: *traversal, Bounds: *bounds,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
