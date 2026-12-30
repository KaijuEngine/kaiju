// Package components exposes the same read-only schema operations in
// authoring sessions and instrumented games.
package components

import (
	"errors"
	"fmt"
	"path"
	"strings"
	"sync"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/engine/component_schema"
)

const (
	Capability = "components"
	List       = "components.list"
	Describe   = "components.describe"
)

func Operations() []session.Operation {
	return []session.Operation{
		{Name: List, Effect: session.Read, Bind: true, Usage: "kaiju.components.list{query='Light*',limit=10} lists component IDs, names, versions and languages. Filter by ID or name, or omit options for all."},
		{Name: Describe, Effect: session.Read, Bind: true, Usage: "kaiju.components.describe{id='gameplay.Spinner'} returns the schema and ordered fields for an exact ID from components.list. Descend into struct.fields and list/array.element (array.length is fixed). Edit a copy of entity:describe().components and assign the complete changed field via entity.components."},
	}
}

// Source provides an ID-ordered catalog and exact lookups on the same snapshot.
type Source interface {
	ComponentSchemas() ([]component_schema.Component, error)
	ComponentSchema(id string) (component_schema.Component, error)
}

// Registry adapts a fixed compiled registry. The session only reads this data,
// and the Lua bridge copies it into fresh tables for each call.
func Registry(load func() ([]component_schema.Component, error)) Source {
	return registry(sync.OnceValues(load))
}

type registry func() ([]component_schema.Component, error)

func (r registry) ComponentSchemas() ([]component_schema.Component, error) { return r() }

func (r registry) ComponentSchema(id string) (component_schema.Component, error) {
	all, err := r()
	if err != nil {
		return component_schema.Component{}, err
	}
	for _, c := range all {
		if c.ID == id {
			return c, nil
		}
	}
	return component_schema.Component{}, fmt.Errorf("unknown component ID %q", id)
}

func Inspect(name string, a session.Args, src Source) (any, error) {
	switch name {
	case Describe:
		id, _ := a["id"].(string)
		if strings.TrimSpace(id) == "" {
			return nil, errors.New("components.describe requires a component id from components.list")
		}
		return src.ComponentSchema(id)
	case List:
		return list(a, src)
	default:
		return nil, fmt.Errorf("unknown component operation %q", name)
	}
}

func list(a session.Args, src Source) ([]session.Args, error) {
	query, ok := a["query"].(string)
	if !ok && a["query"] != nil {
		return nil, errors.New("query must be a string")
	}
	query = strings.ToLower(query)
	glob := strings.ContainsAny(query, "*?[")
	if glob {
		if _, err := path.Match(query, ""); err != nil {
			return nil, fmt.Errorf("invalid component query: %w", err)
		}
	}
	matches := func(s string) bool {
		if glob {
			ok, _ := path.Match(query, strings.ToLower(s))
			return ok
		}
		return strings.Contains(strings.ToLower(s), query)
	}
	var limit int64
	if v, exists := a["limit"]; exists {
		switch n := v.(type) {
		case int:
			limit = int64(n)
		case int64:
			limit = n
		case float64:
			if float64(int64(n)) == n {
				limit = int64(n)
			}
		}
		if limit <= 0 {
			return nil, errors.New("limit must be a positive integer")
		}
	}
	all, err := src.ComponentSchemas()
	if err != nil {
		return nil, err
	}
	out := []session.Args{}
	for _, c := range all {
		if matches(c.ID) || matches(c.Name) {
			out = append(out, session.Args{"id": c.ID, "name": c.Name, "version": c.Version, "language": c.Language})
			if int64(len(out)) == limit {
				break
			}
		}
	}
	return out, nil
}
