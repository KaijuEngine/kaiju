// Package gobuild configures desktop Go commands launched by the editor.
package gobuild

import (
	"os"
	"os/exec"
	"slices"

	"kaijuengine.com/matrix"
)

// WithPrecision keeps generated bindings, games and plugin rebuilds on
// the same matrix layout as the running editor. Never mutate caller tags.
func WithPrecision(tags []string) []string {
	if matrix.FloatBits == 64 && !slices.Contains(tags, "F64") {
		return append(slices.Clip(tags), "F64")
	}
	return tags
}

// Environment keeps an explicit CGO_ENABLED=1 for games or plugins that need it.
// An installed compiler or a machine-wide Go default should not opt users in.
func Environment() []string {
	env := os.Environ()
	if os.Getenv("CGO_ENABLED") != "1" {
		env = append(env, "CGO_ENABLED=0")
	}
	return env
}

func Command(args ...string) *exec.Cmd {
	cmd := exec.Command("go", args...)
	cmd.Env = Environment()
	return cmd
}
