package project

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/localization"
)

// A debug game can report its actual registry without starting the host.
// Use a private result file because init functions may also write to stdout.
func (p *Project) verifyCompiledBindings(executable string, bindings []codegen.GeneratedType) error {
	dir, err := os.MkdirTemp(filepath.Dir(executable), ".kaiju-schema-")
	if err != nil {
		return err
	}
	defer os.Remove(dir)
	output := filepath.Join(dir, "components.json")
	defer os.Remove(output)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, "-generate=schema", "-schema-output="+output)
	cmd.Dir = p.fileSystem.Name()
	cmd.WaitDelay = time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if strings.Contains(stderr.String(), "flag provided but not defined: -schema-output") {
			return fmt.Errorf("game lacks schema inspection support, update the project's engine and main*.go bootstrap files: %w", err)
		}
		return fmt.Errorf("inspect debug game: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	raw, err := os.ReadFile(output)
	if err != nil {
		return fmt.Errorf("missing schema output (check the project's engine and bootstrap version): %w", err)
	}
	var compiled []component_schema.Component
	if err := json.Unmarshal(raw, &compiled); err != nil {
		return fmt.Errorf("decode game schema: %w", err)
	}
	return compareCompiledBindings(bindings, compiled)
}

func compareCompiledBindings(bindings []codegen.GeneratedType, compiled []component_schema.Component) error {
	if compiled == nil {
		return fmt.Errorf("expected a component array")
	}
	registry := make(map[string]component_schema.Component, len(compiled))
	for _, c := range compiled {
		if err := c.Validate(); err != nil {
			return err
		}
		if _, exists := registry[c.ID]; exists {
			return fmt.Errorf("duplicate compiled component %q", c.ID)
		}
		registry[c.ID] = c
	}
	for _, g := range bindings {
		actual, ok := registry[g.RegisterKey]
		if !ok {
			return fmt.Errorf("component %q was discovered but never registered", g.RegisterKey)
		}
		expected, err := validatedComponentSchema(g)
		if err != nil {
			return err
		}
		// Go reflection cannot enumerate named constants. Keep the source
		// enums for the inspector and compare everything else.
		if expected.Language == "go" {
			for i := range expected.Fields {
				clearGoEnums(&expected.Fields[i])
			}
		}
		if !reflect.DeepEqual(expected, actual) {
			for i := range min(len(expected.Fields), len(actual.Fields)) {
				if !reflect.DeepEqual(expected.Fields[i], actual.Fields[i]) {
					return fmt.Errorf("compiled component %q differs from its source schema at field %q", actual.ID, expected.Fields[i].Name)
				}
			}
			return fmt.Errorf("compiled component %q differs from its source schema (compiled fields %d, expected %d)", actual.ID, len(actual.Fields), len(expected.Fields))
		}
		delete(registry, g.RegisterKey)
	}
	for id := range registry {
		return fmt.Errorf("component %q was registered but missing from source discovery", id)
	}
	return nil
}

func clearGoEnums(f *component_schema.Field) {
	f.Enum = nil
	if f.Element != nil {
		clearGoEnums(f.Element)
	}
	for i := range f.Fields {
		clearGoEnums(&f.Fields[i])
	}
}

// ComponentBindings is a read-only discovery snapshot. Hold one across a
// script so an editor refresh cannot change the meaning of a listed ID.
type ComponentBindings []codegen.GeneratedType

func (p *Project) ComponentSchemas() ([]component_schema.Component, error) {
	return ComponentBindings(p.EntityData()).ComponentSchemas()
}

func (p *Project) ComponentSchema(id string) (component_schema.Component, error) {
	return ComponentBindings(p.EntityData()).ComponentSchema(id)
}

// ComponentSchemas describes a single discovery snapshot in component ID order.
// The returned metadata is owned by the caller. Reject ambiguous IDs before a
// consumer can accidentally select a different component by discovery order.
func (snapshot ComponentBindings) ComponentSchemas() ([]component_schema.Component, error) {
	bindings := slices.Clone(snapshot)
	slices.SortFunc(bindings, func(a, b codegen.GeneratedType) int {
		return strings.Compare(a.RegisterKey, b.RegisterKey)
	})
	schemas := make([]component_schema.Component, len(bindings))
	for i, g := range bindings {
		if i > 0 && bindings[i-1].RegisterKey == g.RegisterKey {
			return nil, localization.Errorf("duplicate component ID %q", g.RegisterKey)
		}
		schema, err := validatedComponentSchema(g)
		if err != nil {
			return nil, err
		}
		schemas[i] = schema
	}
	return schemas, nil
}

// ComponentSchema describes one component by its existing stage registration
// key. An invalid, unrelated component doesn't prevent inspecting this one.
func (bindings ComponentBindings) ComponentSchema(id string) (component_schema.Component, error) {
	var match *codegen.GeneratedType
	for i := range bindings {
		if bindings[i].RegisterKey != id {
			continue
		}
		if match != nil {
			return component_schema.Component{}, localization.Errorf("duplicate component ID %q", id)
		}
		match = &bindings[i]
	}
	if match == nil {
		return component_schema.Component{}, localization.Errorf("unknown component ID %q", id)
	}
	return validatedComponentSchema(*match)
}

func validatedComponentSchema(g codegen.GeneratedType) (component_schema.Component, error) {
	schema, err := g.ComponentSchema()
	if err == nil {
		err = schema.Validate()
	}
	if err != nil {
		return component_schema.Component{}, localization.Errorf("component %q: %w", g.RegisterKey, err)
	}
	return schema, nil
}
