// Run go run ./generators/spirv from src with glslc on PATH.
// Every .shader is a recipe. prebuilt.json adds standalone modules such as
// compute kernels and paged vertex variants that have no .shader of their own.
package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/shaderbuild"
	"kaijuengine.com/rendering/spirv"
)

const renderer = "editor/editor_embedded_content/editor_content/renderer"

//go:embed prebuilt.json
var standalone []byte

type recipe struct {
	Source, Flags, Output string
	Debug                 bool
}

type bundle struct {
	recipes map[string]recipe
	files   map[string][]byte
}

func main() {
	b, err := build(renderer)
	if err == nil {
		err = publish(b.files)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("Built %d shader definitions and %d SPIR-V modules\n", len(b.files)-len(b.recipes), len(b.recipes))
}

func build(root string) (*bundle, error) {
	paths, err := filepath.Glob(filepath.Join(root, "shaders", "*.shader"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no .shader definitions in %s/shaders", root)
	}
	b := &bundle{make(map[string]recipe), make(map[string][]byte)}
	resolve := func(name string) string { return filepath.ToSlash(filepath.Join(root, "src", name)) }
	names := make(map[string]string)
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var data rendering.ShaderData
		if err = json.Unmarshal(raw, &data); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if other, used := names[data.Name]; used {
			return nil, fmt.Errorf("%s and %s share shader cache name %q", other, path, data.Name)
		}
		names[data.Name] = path
		data, stages, err := shaderbuild.Build(data, resolve)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		for _, stage := range shaderbuild.Stages(&data) {
			if stage.Path == "" && *stage.SPV == "" {
				continue
			}
			r := recipe{stage.Path, stage.Flags, *stage.SPV, data.EnableDebug}
			if err = b.add(root, r, stages[stage.Name]); err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
		}
		b.files[path], err = json.Marshal(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	var extra []recipe
	if err = json.Unmarshal(standalone, &extra); err != nil {
		return nil, err
	}
	for _, r := range extra {
		binary, err := shaderbuild.Compile(resolve(r.Source), r.Flags, r.Debug)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", r.Output, err)
		}
		// These do not pass through the ordinary draw adapter. In particular
		// the paged vertex stage has a separate descriptor set and host layout.
		m, err := spirv.Parse(binary)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", r.Output, err)
		}
		entries := m.EntryPoints()
		if len(entries) != 1 {
			return nil, fmt.Errorf("%s: expected one entry point", r.Output)
		}
		if _, err = m.Reflect("main", entries[0].Model); err != nil {
			return nil, fmt.Errorf("%s: %w", r.Output, err)
		}
		if err = b.add(root, r, binary); err != nil {
			return nil, err
		}
	}
	return b, nil
}

func (b *bundle) add(root string, r recipe, binary []byte) error {
	if len(binary) == 0 || filepath.Base(r.Output) != r.Output || filepath.Ext(r.Output) != ".spv" {
		return fmt.Errorf("invalid source/output pair %q -> %q", r.Source, r.Output)
	}
	path := filepath.Join(root, "spv", r.Output)
	if old, ok := b.recipes[path]; ok && (old != r || !bytes.Equal(b.files[path], binary)) {
		return fmt.Errorf("conflicting builds of %s: %+v and %+v", path, old, r)
	}
	b.recipes[path] = r
	b.files[path] = binary
	return nil
}

// Compile and validate the entire stock set before writing anything. On an
// I/O failure restore any files published earlier in the same generation.
func publish(files map[string][]byte) error {
	previous := make(map[string][]byte)
	for _, path := range slices.Sorted(maps.Keys(files)) {
		old, err := os.ReadFile(path)
		switch {
		case errors.Is(err, os.ErrNotExist):
			previous[path] = nil
		case err == nil && bytes.Equal(old, files[path]):
			continue
		case err == nil:
			previous[path] = old
		}
		if err == nil || errors.Is(err, os.ErrNotExist) {
			err = os.WriteFile(path, files[path], 0644)
		}
		if err != nil {
			for name, original := range previous {
				if original == nil {
					if removeErr := os.Remove(name); !errors.Is(removeErr, os.ErrNotExist) {
						err = errors.Join(err, removeErr)
					}
				} else {
					err = errors.Join(err, os.WriteFile(name, original, 0644))
				}
			}
			return err
		}
	}
	return nil
}
