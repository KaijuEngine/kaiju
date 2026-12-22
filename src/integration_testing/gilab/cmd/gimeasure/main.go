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
	flag.Parse()
	if err := gilab.MeasureCache(os.Stdout, *suite, *adaptive); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
