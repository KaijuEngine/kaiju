package content_workspace

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/editor/project"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
)

func TestDeletionWarningsCheckAllSourcesAndStopOnFailure(t *testing.T) {
	targets := []content_database.CachedContent{
		{Path: "Content/free.png", Config: content_database.ContentConfig{ID: "free"}},
		{Path: "Content/used.png", Config: content_database.ContentConfig{ID: "used"}},
	}
	items, err := deletionWarnings(nil, targets, func(id string) ([]project.ContentReference, error) {
		if id == "used" {
			return make([]project.ContentReference, 2), nil
		}
		return nil, nil
	})
	if err != nil || len(items) != 2 || items[1] != "Content/free.png" || !strings.Contains(items[0], "Content/used.png") || !strings.Contains(items[0], "2 sources") {
		t.Fatalf("unexpected warnings %v: %v", items, err)
	}
	failed := errors.New("scan failed")
	_, err = deletionWarnings(nil, targets, func(string) ([]project.ContentReference, error) { return nil, failed })
	if !errors.Is(err, failed) || !strings.Contains(err.Error(), targets[0].Path) {
		t.Fatalf("lost reference scan error: %v", err)
	}
}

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

func TestLocalizedDeletionWarningsKeepFileIdentity(t *testing.T) {
	messages, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := messages.SetLocale("de-AT"); err != nil {
		t.Fatal(err)
	}
	const file = "Content/Über {count}.png"
	for _, count := range []int{1, 2} {
		items, err := deletionWarnings(messages, []content_database.CachedContent{{Path: file}}, func(string) ([]project.ContentReference, error) { return make([]project.ContentReference, count), nil })
		if err != nil {
			t.Fatal(err)
		}
		want := messages.Plural("editor.content.sourceReferences", count, localization.Args{"file": file})
		if len(items) != 1 || items[0] != want || !strings.Contains(items[0], file) {
			t.Fatalf("unexpected localized warning %q", items)
		}
	}
}
