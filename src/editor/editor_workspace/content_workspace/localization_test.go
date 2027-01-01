package content_workspace

import (
	"errors"
	"os"
	"strings"
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/assets/svg"
	"kaijuengine.com/localization"
)

func TestContentReportKeepsNamesAndPaths(t *testing.T) {
	m, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetLocale("fr-CA"); err != nil {
		t.Fatal(err)
	}
	const name = "Équipe {count} 100%"
	plan := &db.ProjectImport{Source: "Imports/" + name + ".glb", Path: "Content/Stage.glb"}
	diff := db.ModelDiff{SourceChanged: true, Removed: []string{"Material", "{name}"}}
	report := modelReviewText(m, plan, diff, []string{name})
	for _, want := range []string{plan.Source, plan.Path, name, "Material, {name}", m.Plural("editor.content.model.instances", 1, nil), m.Text("editor.content.model.missing")} {
		if !strings.Contains(report, want) {
			t.Fatalf("missing %q in %q", want, report)
		}
	}
	if strings.Contains(report, "[editor.") || report == modelReviewText(nil, plan, diff, []string{name}) {
		t.Fatalf("untranslated report: %q", report)
	}
	if CategoryCaption(m, "Material") == "Material" || CategoryCaption(m, name) != name {
		t.Fatal("only known type captions should change")
	}
	duplicate := db.DuplicateIdError{Id: name}
	if got := contentDiagnostic(m, duplicate, "fallback"); !strings.Contains(got, name) {
		t.Fatalf("lost ID in %q", got)
	}
}

func TestContentLocalizedDiagnostics(t *testing.T) {
	m, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetLocale("de-AT"); err != nil {
		t.Fatal(err)
	}
	_, err = svg.Inspect([]byte(`<svg viewBox="oops"/>`))
	if err == nil {
		t.Fatal("expected an invalid viewBox")
	}
	if got := svgDiagnostic(m, err); !strings.Contains(got, "viewBox") || !strings.Contains(got, "1,") || strings.Contains(got, "[editor.") {
		t.Fatalf("lost field or source location in %q", got)
	}
	if got := compressionDiagnostic(m, errors.New("candidate contains only the base level"), "fallback"); got != m.Text("editor.content.compression.baseOnly") {
		t.Fatalf("unexpected compression diagnostic: %q", got)
	}
	cache := db.New()
	w := newFocusWorkspace(t, &cache)
	w.Host.Messages = m
	w.editRVT("", "Content/Test.rvt")
	if w.rvt == nil {
		t.Fatal("missing RVT dialog")
	}
	defer w.rvt.close(nil)
	w.rvt.el("tileSize").UI.ToInput().SetTextWithoutEvent("9")
	if _, err := w.rvt.draft(); err == nil || err.Error() != m.Text("editor.content.rvt.tileSize") {
		t.Fatalf("unexpected tile size diagnostic: %v", err)
	}
	w.rvt.el("tileSize").UI.ToInput().SetTextWithoutEvent("x")
	if _, err := w.rvt.draft(); err == nil || !strings.Contains(err.Error(), m.Text("editor.content.tileSizeInTexels")) {
		t.Fatalf("missing translated field: %v", err)
	}
}

func TestLocalizedContentRootPreservesPaths(t *testing.T) {
	m, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetLocale("de"); err != nil {
		t.Fatal(err)
	}
	cache := db.New()
	w := newFocusWorkspace(t, &cache)
	w.Host.Messages = m
	if err := cache.SetFolder("Content/Content"); err != nil {
		t.Fatal(err)
	}
	w.refreshFolders()
	for template, label := range map[string]int{"crumbTemplate": 0, "folderTemplate": 1} {
		rows := w.el(template).Parent.Value().Children[1:]
		if rows[0].Attribute("data-path") != "Content" || rows[0].Children[label].InnerLabel().Text() != m.Text("editor.content") {
			t.Fatalf("wrong root in %s", template)
		}
		if template == "crumbTemplate" && (rows[1].Attribute("data-path") != "Content/Content" || rows[1].Children[label].InnerLabel().Text() != "Content") {
			t.Fatal("authored folder was translated")
		}
	}
}
