// The recovery executable intentionally has no imports from the editor UI.
package main

import (
	"fmt"
	"os"

	"kaijuengine.com/editor/internal/updater"
)

const question = "Kaiju has been starting for 60 seconds. Restore the previous version or keep waiting?"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "prompt" {
		if !dialog(question, true) {
			os.Exit(1)
		}
		return
	}
	apply := len(os.Args) == 2 && os.Args[1] == "apply"
	if err := updater.RunHelper(apply); err != nil {
		fmt.Println(err)
		fmt.Fprintln(os.Stderr, err)
		dialog(err.Error(), false)
		os.Exit(1)
	}
}
