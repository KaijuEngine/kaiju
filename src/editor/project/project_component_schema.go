package project

import (
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/engine/component_schema"
)

// ComponentSchemas describes a single discovery snapshot in component ID order.
// The returned metadata is owned by the caller. Reject ambiguous IDs before a
// consumer can accidentally select a different component by discovery order.
func (p *Project) ComponentSchemas() ([]component_schema.Component, error) {
	bindings := slices.Clone(p.EntityData())
	slices.SortFunc(bindings, func(a, b codegen.GeneratedType) int {
		return strings.Compare(a.RegisterKey, b.RegisterKey)
	})
	schemas := make([]component_schema.Component, len(bindings))
	for i, g := range bindings {
		if i > 0 && bindings[i-1].RegisterKey == g.RegisterKey {
			return nil, fmt.Errorf("duplicate component ID %q", g.RegisterKey)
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
func (p *Project) ComponentSchema(id string) (component_schema.Component, error) {
	bindings := p.EntityData()
	var match *codegen.GeneratedType
	for i := range bindings {
		if bindings[i].RegisterKey != id {
			continue
		}
		if match != nil {
			return component_schema.Component{}, fmt.Errorf("duplicate component ID %q", id)
		}
		match = &bindings[i]
	}
	if match == nil {
		return component_schema.Component{}, fmt.Errorf("unknown component ID %q", id)
	}
	return validatedComponentSchema(*match)
}

func validatedComponentSchema(g codegen.GeneratedType) (component_schema.Component, error) {
	schema, err := g.ComponentSchema()
	if err == nil {
		err = schema.Validate()
	}
	if err != nil {
		return component_schema.Component{}, fmt.Errorf("component %q: %w", g.RegisterKey, err)
	}
	return schema, nil
}
