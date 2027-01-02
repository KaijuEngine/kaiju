// Compare the linear CPU reference at patches in the authored room.
// Run from src with the two complete benchmark projects as arguments.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

func load(path string) *lighting.ProbeField {
	fs, err := os.OpenRoot(path)
	if err != nil {
		log.Fatal(err)
	}
	defer fs.Close()
	b, err := fs.ReadFile("database/lighting.json")
	if err != nil {
		log.Fatal(err)
	}
	var config lighting.Config
	if err := json.Unmarshal(b, &config); err != nil {
		log.Fatal(err)
	}
	for key, bake := range config.GIBakes {
		if strings.HasSuffix(key, "@") {
			f, err := bake.ReadField(fs)
			if err != nil {
				log.Fatal(err)
			}
			return f
		}
	}
	log.Fatal("missing Stage bake")
	return nil
}
func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: compare/main.go room-project room-with-panel-off-project")
	}
	on, off := load(os.Args[1]), load(os.Args[2])
	change := func(pos, n matrix.Vec3) matrix.Float {
		lit, a := on.Sample(pos, n)
		dark, b := off.Sample(pos, n)
		if a < .99 || b < .99 {
			log.Fatalf("incomplete coverage at %v (%g, %g)", pos, a, b)
		}
		return matrix.Abs(lit[0] - dark[0])
	}
	reference := change(matrix.Vec3{-2, 1.5, -2}, matrix.Vec3{-1, 0, 0})
	if !(reference > .001) {
		log.Fatal("missing illuminated reference")
	}
	var peak matrix.Float
	for _, x := range []matrix.Float{-3.45, -3.6, -4, -4.5, -5.25} {
		for _, z := range []matrix.Float{-1, -2, -3, -4} {
			for _, y := range []matrix.Float{.25, 1.5, 2.75} {
				peak = max(peak, change(matrix.Vec3{x, y, z}, matrix.Vec3Up()))
			}
		}
	}
	fmt.Printf("exposed red change %.6g, largest sealed change %.6g (%.4f%% of exposed)\n", reference, peak, 100*peak/reference)
	if peak > .01*reference {
		log.Fatal("sealed change exceeds one percent")
	}
}
