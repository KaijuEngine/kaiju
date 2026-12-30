package component_schema

import (
	"fmt"
	"slices"
)

func (f Field) Composite() bool {
	return f.Kind == Struct || f.Kind == Array || f.Kind == List
}

// Child resolves authored names and migration aliases inside records.
func (f Field) Child(key string) (Field, bool) {
	for _, c := range f.Fields {
		if c.Name == key || slices.Contains(c.Formerly, key) {
			return c, true
		}
	}
	return Field{}, false
}

// MapLeaves visits a saved tree without modifying the source or discarding
// unknown entries. Use one-based paths in diagnostics and reference reports.
func (f Field) MapLeaves(path string, value any, visit func(string, Field, any) any) any {
	switch f.Kind {
	case Struct:
		if m, ok := value.(map[string]any); ok {
			out := make(map[string]any, len(m))
			for k, x := range m {
				if c, ok := f.Child(k); ok {
					x = c.MapLeaves(path+"."+k, x, visit)
				}
				out[k] = x
			}
			return out
		}
	case Array, List:
		if a, ok := value.([]any); ok && f.Element != nil {
			out := make([]any, len(a))
			for i, x := range a {
				out[i] = f.Element.MapLeaves(fmt.Sprintf("%s[%d]", path, i+1), x, visit)
			}
			return out
		}
	default:
		return visit(path, f, value)
	}
	return value
}

// Contains reports whether a traversal can reach a field of the given kind.
func (f Field) Contains(kind Kind) bool {
	if f.Kind == kind {
		return true
	}
	if f.Element != nil {
		return f.Element.Contains(kind)
	}
	for _, c := range f.Fields {
		if c.Contains(kind) {
			return true
		}
	}
	return false
}
