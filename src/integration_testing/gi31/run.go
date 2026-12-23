// Package gi31 selects a hardware configuration for the identical GI30 scene.
package gi31

import (
	"fmt"
	"os"

	"kaijuengine.com/integration_testing/gi30"
	"kaijuengine.com/rendering/gi/trace"
	"kaijuengine.com/rendering/offscreen"
)

type Pose = gi30.Pose
type Draw = gi30.Draw

func Profile() string {
	if name := os.Getenv("GI31_PROFILE"); name != "" {
		return name
	}
	return "fast"
}
func Policy(name string) (trace.Policy, error) {
	var policy trace.Policy
	switch name {
	case "base":
	case "staged":
		policy.Resident = true
	case "mapped", "full", "fast", "direct":
		policy.Resident = name != "mapped"
		policy.Split = true
		policy.Sparse = name != "full"
	default:
		return policy, fmt.Errorf("unknown GI31 profile %q", name)
	}
	return policy, nil
}
func Run(w, h int, path string, run func(Draw) error) error {
	name := Profile()
	policy, err := Policy(name)
	if err != nil {
		return err
	}
	policy.RGBA = os.Getenv("GI31_RGBA") == "1"
	var info offscreen.ResidentInfo
	policy.Info = &info
	return gi30.RunWithPolicy(w, h, path, policy, func(draw Draw) error {
		fmt.Fprintf(os.Stderr, "GI31 profile=%s rgba=%t memory=%+v\n", name, policy.RGBA, info)
		if name == "direct" {
			return run(func(p Pose) ([]uint32, error) { p.Mode = 1; return draw(p) })
		}
		return run(draw)
	})
}
