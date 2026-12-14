// Package shaderbuild compiles and reflects shader assets for editor and generator use.
// Runtime shader loading consumes the saved layouts and does not invoke glslc.
package shaderbuild

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode"

	"kaijuengine.com/rendering"
)

// Stage links an authored source and its compiler options to the corresponding
// output path (stock content) or content ID (editor project).
type Stage struct {
	Name, Path, Flags string
	SPV               *string
}

// Stages includes absent stages so a save can clear obsolete output references.
func Stages(d *rendering.ShaderData) []Stage {
	return []Stage{
		{"Vertex", d.Vertex, d.VertexFlags, &d.VertexSpv},
		{"Fragment", d.Fragment, d.FragmentFlags, &d.FragmentSpv},
		{"Geometry", d.Geometry, d.GeometryFlags, &d.GeometrySpv},
		{"TessellationControl", d.TessellationControl, d.TessellationControlFlags, &d.TessellationControlSpv},
		{"TessellationEvaluation", d.TessellationEvaluation, d.TessellationEvaluationFlags, &d.TessellationEvaluationSpv},
		{"Compute", d.Compute, d.ComputeFlags, &d.ComputeSpv},
	}
}

// Build leaves publication to the caller. A failed build returns no partial outputs.
func Build(data rendering.ShaderData, resolve func(string) string) (rendering.ShaderData, map[string][]byte, error) {
	binaries := make(map[string][]byte)
	for _, stage := range Stages(&data) {
		if stage.Path == "" {
			// Property validation uses the SPV references to identify compute
			// shaders. Discard references to removed stages before reflecting.
			*stage.SPV = ""
			continue
		}
		if data.Compute != "" && stage.Name != "Compute" {
			return data, nil, fmt.Errorf("%s: cannot combine Compute and %s stages", data.Name, stage.Name)
		}
		code, err := Compile(resolve(stage.Path), stage.Flags, data.EnableDebug)
		if err != nil {
			return data, nil, fmt.Errorf("%s %s (%s): %w", data.Name, stage.Name, stage.Path, err)
		}
		binaries[stage.Name] = code
	}
	if len(binaries) == 0 {
		return data, nil, fmt.Errorf("%s: no shader sources", data.Name)
	}
	if err := rendering.ReflectShader(&data, binaries); err != nil {
		return data, nil, err
	}
	return data, binaries, nil
}

// Compile returns glslc's binary output unchanged. Diagnostics use stderr only.
func Compile(path, flags string, debug bool) ([]byte, error) {
	return run(path, flags, debug, "-o", "-")
}

// Dependencies uses glslc's preprocessor line markers to watch the files it
// actually read. Its Make-style -M output loses spaces in filenames.
func Dependencies(path, flags string, debug bool) ([]string, error) {
	data, err := run(path, flags, debug, "-E")
	if err != nil {
		return nil, err
	}
	paths := []string{filepath.Clean(path)}
	for line := range strings.Lines(string(data)) {
		if !strings.HasPrefix(line, "#line ") {
			continue
		}
		_, name, ok := strings.Cut(line, "\"")
		if ok {
			if name, ok := strings.CutSuffix(strings.TrimSpace(name), "\""); ok {
				paths = append(paths, filepath.Clean(name))
			}
		}
	}
	return paths, nil
}

func run(path, flags string, debug bool, output ...string) ([]byte, error) {
	args, err := splitFlags(flags)
	if err != nil {
		return nil, err
	}
	if debug {
		args = append(args, "-g")
	}
	args = append(args, output...)
	cmd := exec.Command("glslc", append(args, path)...)
	data, err := cmd.Output()
	if exit, ok := err.(*exec.ExitError); ok {
		return nil, fmt.Errorf("glslc: %w: %s", err, strings.TrimSpace(string(exit.Stderr)))
	}
	return data, err
}

// Parse the single flags field without invoking a shell. Preserve Windows
// backslashes in paths, and allow quoted values containing spaces.
func splitFlags(flags string) ([]string, error) {
	var args []string
	var b strings.Builder
	var quote rune
	for _, r := range flags {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				b.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
		case unicode.IsSpace(r):
			if b.Len() != 0 {
				args = append(args, b.String())
				b.Reset()
			}
		default:
			b.WriteRune(r)
		}
	}
	if quote != 0 {
		return nil, errors.New("unterminated quote in shader compiler flags")
	}
	if b.Len() != 0 {
		args = append(args, b.String())
	}
	for _, arg := range args {
		if strings.HasPrefix(arg, "-o") || strings.HasPrefix(arg, "-M") || arg == "-E" || arg == "-S" || arg == "--" || strings.HasPrefix(arg, "@") {
			return nil, fmt.Errorf("shader compiler output is managed by Kaiju, unsupported flag %q", arg)
		}
	}
	return args, nil
}
