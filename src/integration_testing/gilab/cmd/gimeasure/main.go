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
	traversal := flag.String("traversal", "auto", "auto, scalar or packed BVH intersection tests")
	flag.Parse()
	if err := gilab.MeasureTraversal(os.Stdout, *suite, *adaptive, *spatial, *traversal); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
