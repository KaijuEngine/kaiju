package content_workspace

import (
	"slices"
	"testing"

	"kaijuengine.com/engine/ui/markup/document"
)

func TestRemoveContentEntriesDuringMeshRefresh(t *testing.T) {
	row := func(id string) *document.Element {
		e := &document.Element{}
		e.SetAttribute("data-content-id", id)
		return e
	}
	template, other := &document.Element{}, row("other")
	entries := []*document.Element{template, row("mesh"), row("material"), other}
	for _, key := range []string{"case", "floor", "door"} {
		child := row("mesh")
		child.SetAttribute("data-parent-id", "mesh")
		child.SetAttribute("data-mesh-key", key)
		entries = append(entries, child)
	}
	RemoveContentEntries(entries, []string{"mesh", "material", "missing", "mesh", ""}, func(e *document.Element) {
		// Document.removeIndexedElement compacts the same backing array.
		i := slices.Index(entries, e)
		entries = slices.Delete(entries, i, i+1)
	})
	if !slices.Equal(entries, []*document.Element{template, other}) {
		t.Fatal("refresh must remove the mesh, all its submeshes and its material only")
	}
}
