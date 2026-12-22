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
	flag.Parse()
	if err := gilab.Measure(os.Stdout, *suite); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
