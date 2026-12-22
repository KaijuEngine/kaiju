package content_database

import (
	"bytes"
	"testing"
)

func TestMotionImportAndSave(t *testing.T) {
	root, dir := newConfigFS(t)
	cache := New()
	bad := []byte(`{"version":1,"width":320,"height":180,"shapes":[{"id":"bad","type":"instance","asset":"../elsewhere"}]}`)
	valid := []byte(`{"version":1,"width":320,"height":180,"shapes":[{"id":"dot","type":"circle","radius":12}]}`)
	writeFile(t, dir, "Imports/Bad.kmotion", bad)
	if _, err := PlanProjectImport(root, "Imports/Bad.kmotion", ""); err == nil {
		t.Fatal("planned import with a path in place of a Content ID")
	}
	if _, err := Import(root.FullPath("Imports/Bad.kmotion"), root, &cache, ""); err == nil || root.FileExists("Content/Bad.kmotion") {
		t.Fatal("invalid motion was copied into the project", err)
	}
	writeFile(t, dir, "Imports/Intro.kmotion", valid)
	plan, err := PlanProjectImport(root, "Imports/Intro.kmotion", "")
	if err != nil || plan.Kind != "Motion" {
		t.Fatal(plan, err)
	}
	imports, err := Import(root.FullPath("Imports/Intro.kmotion"), root, &cache, "")
	if err != nil || len(imports) != 1 {
		t.Fatal(imports, err)
	}
	id := imports[0].Id
	edit := bytes.Replace(valid, []byte(`"radius":12`), []byte(`"radius":18`), 1)
	for _, source := range [][]byte{edit, valid} {
		if err := cache.WriteDocument(root, id, source); err != nil {
			t.Fatal(err)
		}
		if err := cache.WriteDocument(root, id, bad); err == nil {
			t.Fatal("invalid source replaced the saved document")
		}
		fresh, err := ReadSources(root)
		if err != nil {
			t.Fatal(err)
		}
		cc, err := fresh.Read(id)
		if err != nil || cc.Config.Type != "Motion" || cc.Path != cc.ContentPath() {
			t.Fatal(cc, err)
		}
		got, err := root.ReadFile(cc.ContentPath())
		if err != nil || !bytes.Equal(got, source) {
			t.Fatal(string(got), err)
		}
	}
	copy, err := CreateDocumentAt(root, &cache, "Content/Copy.kmotion", valid)
	if err != nil || copy.Id() == id {
		t.Fatal(copy, err)
	}
	writeFile(t, dir, copy.Path, bad)
	if _, err := Reimport(copy.Id(), root, &cache); err == nil {
		t.Fatal("reimport accepted broken document")
	}
	writeFile(t, dir, copy.Path, valid)
	if _, err := Reimport(copy.Id(), root, &cache); err != nil || cache.CheckConversions() != nil {
		t.Fatal("repaired source failed to clear the import error", err)
	}
}
