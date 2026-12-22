package content_database

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const svgSource = "\ufeff" + `<svg xmlns="http://www.w3.org/2000/svg" width="12px" viewBox="0 0 12 24">` + "\r\n" +
	`<defs><path id="p" d="M0 0h2"/></defs><use href="#p"/></svg>` + "\r\n"

func TestSVGImportPreservesSource(t *testing.T) {
	root, dir := newConfigFS(t)
	cat, ok := CategoryFromTypeName("SVG")
	if !ok || len(cat.ExtNames()) != 1 || cat.ExtNames()[0] != ".svg" {
		t.Fatalf("SVG category = %v", cat)
	}
	writeFile(t, dir, "icon.SVG", []byte(svgSource))
	src := filepath.Join(dir, "icon.SVG")
	proc, err := cat.Import(src, root)
	if err != nil || len(proc.Variants) != 1 || proc.Variants[0].Name != "icon" || string(proc.Variants[0].Data) != svgSource {
		t.Fatal(proc, err)
	}
	cache := New()
	result, err := Import(src, root, &cache, "")
	if err != nil || len(result) != 1 {
		t.Fatal(result, err)
	}
	cc, err := cache.Read(result[0].Id)
	if err != nil || cc.Config.Type != "SVG" || cc.ContentPath() != "Content/icon.SVG" || cc.Product != "" || cc.Virtual {
		t.Fatal(cc, err)
	}
	checkSVGWidth(t, cc, 12)
	data, err := root.ReadFile(cc.Path)
	if err != nil || string(data) != svgSource {
		t.Fatalf("source = %q, err = %v", data, err)
	}
	// File drop and automated import must agree on the same manifest ID.
	plan, err := PlanProjectImport(root, cc.Path, "")
	if err != nil || plan.Kind != "SVG" || plan.SourceText() != svgSource {
		t.Fatal(plan, err)
	}
	entries, err := plan.Commit(t.Context(), &cache)
	if err != nil || len(entries) != 1 || entries[0].Id() != cc.Id() || len(cache.List()) != 1 || root.Exists(".kaiju/products") {
		t.Fatal(entries, err)
	}
	checkSVGWidth(t, entries[0], 12)
}

func checkSVGWidth(t *testing.T, cc CachedContent, width int) {
	t.Helper()
	meta, ok := cc.SVGMetadata()
	if !ok || !meta.HasWidth || int(meta.Width) != width || cc.ImportError() != nil || cc.Missing {
		t.Fatalf("expected width %d, got %+v (present=%v, error=%v)", width, meta, ok, cc.ImportError())
	}
}

func TestSVGRejectsBeforePublishing(t *testing.T) {
	root, dir := newConfigFS(t)
	cache := New()
	src := filepath.Join(dir, "unsafe.svg")
	for _, raw := range []string{`<svg>`, `<svg><image href="other.png"/></svg>`, `<svg><script/></svg>`} {
		writeFile(t, dir, "unsafe.svg", []byte(raw))
		if _, err := (SVG{}).Import(src, root); err == nil {
			t.Fatalf("converter accepted %q", raw)
		}
		if _, err := Import(src, root, &cache, ""); err == nil {
			t.Fatalf("file drop accepted %q", raw)
		}
		if _, err := PlanProjectImport(root, "unsafe.svg", ""); err == nil {
			t.Fatalf("planner accepted %q", raw)
		}
		if _, err := CreateDocumentAt(root, &cache, "Content/unsafe.svg", []byte(raw)); err == nil {
			t.Fatalf("document write accepted %q", raw)
		}
		if root.Exists("Content/unsafe.svg") || root.Exists(ManifestPath("Content")) || len(cache.List()) != 0 {
			t.Fatalf("rejected import left content for %q", raw)
		}
	}
}

func TestSVGFolderDrop(t *testing.T) {
	root, dir := newConfigFS(t)
	cache := New()
	writeFile(t, dir, "Art/UI/valid.svg", []byte(svgSource))
	writeFile(t, dir, "Art/UI/invalid.svg", []byte(`<svg><image href="sibling.png"/></svg>`))
	files, err := cache.AddFolder(root, filepath.Join(dir, "Art"))
	if err != nil || len(files) != 1 || root.Exists("Content/Art/UI/invalid.svg") {
		t.Fatal(files, err)
	}
	if got, err := root.ReadFile("Content/Art/UI/valid.svg"); err != nil || string(got) != svgSource {
		t.Fatalf("folder drop produced %q, %v", got, err)
	}
}

func TestSVGDiscoveryAndRepair(t *testing.T) {
	root, dir := newConfigFS(t)
	cache := New()
	const name = "Content/UI/badge.svg"
	const valid = `<svg width="12"/>`
	writeFile(t, dir, name, []byte(valid))
	if err := cache.Build(root); err != nil {
		t.Fatal(err)
	}
	cc, err := cache.Resolve(name)
	if err != nil {
		t.Fatal(err)
	}
	checkSVGWidth(t, cc, 12)
	// Same-size edit with an unchanged timestamp must not trust cached metadata.
	info, err := root.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, name, []byte(`<svg width="24"/>`))
	if err := os.Chtimes(root.FullPath(name), info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := cache.Build(root); err != nil {
		t.Fatal(err)
	}
	changed, err := cache.Read(cc.Id())
	if err != nil {
		t.Fatal(err)
	}
	checkSVGWidth(t, changed, 24)
	writeFile(t, dir, name, []byte(`<svg><image href="other.png"/></svg>`))
	checkInvalid := func(c *Cache) {
		t.Helper()
		broken, err := c.Read(cc.Id())
		_, hasMeta := broken.SVGMetadata()
		if err != nil || broken.Missing || broken.ImportError() == nil || hasMeta || broken.Path != name {
			t.Fatalf("expected invalid source at same ID, got %+v, %v", broken, err)
		}
		if err := c.CheckConversions(); err == nil || !strings.Contains(err.Error(), name) {
			t.Fatalf("missing build diagnostic: %v", err)
		}
	}
	if _, err := Reimport(cc.Id(), root, &cache); err == nil {
		t.Fatal("reimport accepted external image")
	}
	checkInvalid(&cache)
	if err := cache.Build(root); err != nil {
		t.Fatal(err)
	}
	checkInvalid(&cache)
	reopened := New()
	if err := reopened.Build(root); err != nil {
		t.Fatal(err)
	}
	checkInvalid(&reopened)
	readonly, err := ReadSources(root)
	if err != nil {
		t.Fatal(err)
	}
	checkInvalid(readonly)
	if err := RefreshDebugIndex(root, "entry", ""); err == nil {
		t.Fatal("debug index accepted invalid SVG")
	}
	writeFile(t, dir, name, []byte(valid))
	if _, err := Reimport(cc.Id(), root, &reopened); err != nil {
		t.Fatal(err)
	}
	if err := reopened.CheckConversions(); err != nil {
		t.Fatal(err)
	}
	repaired, err := reopened.Read(cc.Id())
	if err != nil {
		t.Fatal(err)
	}
	checkSVGWidth(t, repaired, 12)
}

func TestSVGDocumentWrites(t *testing.T) {
	root, _ := newConfigFS(t)
	cache := New()
	cc, err := SaveDocument("heart", "", []byte(svgSource), SVG{}, root, &cache)
	if err != nil {
		t.Fatal(err)
	}
	checkSVGWidth(t, cc, 12)
	if err := cache.WriteDocument(root, cc.Id(), []byte("<svg>")); err == nil {
		t.Fatal("invalid overwrite succeeded")
	}
	if got, err := root.ReadFile(cc.Path); err != nil || !bytes.Equal(got, []byte(svgSource)) {
		t.Fatalf("original changed: %q %v", got, err)
	}
	edited, err := SaveDocument("heart", cc.Id(), []byte(`<svg width="48"/>`), SVG{}, root, &cache)
	if err != nil || edited.Id() != cc.Id() {
		t.Fatal(edited, err)
	}
	checkSVGWidth(t, edited, 48)
}
