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
	bounds := flag.String("bounds", "auto", "direct brightness bounds during relighting: auto, on or off")
	traversal := flag.String("traversal", "auto", "auto, scalar or packed BVH intersection tests")
	flag.Parse()
	if *events && *hold || *pipeline && (*events || *hold) {
		fmt.Fprintln(os.Stderr, "select just one of -pipeline, -hold and -events")
		os.Exit(2)
	}
	err := gilab.MeasureWithOptions(os.Stdout, *suite, gilab.MeasureOptions{
		Adaptive: *adaptive, Spatial: *spatial, Predictive: *predictive, Selective: *selective,
		Direct: *direct, Pipeline: *pipeline, Hold: *hold, Events: *events, Traversal: *traversal, Bounds: *bounds,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
