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
	traversal := flag.String("traversal", "auto", "auto, scalar or packed BVH intersection tests")
	flag.Parse()
	var err error
	if *predictive {
		err = gilab.MeasurePredictive(os.Stdout, *suite, *traversal)
	} else {
		err = gilab.MeasureTraversal(os.Stdout, *suite, *adaptive, *spatial, *traversal)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
