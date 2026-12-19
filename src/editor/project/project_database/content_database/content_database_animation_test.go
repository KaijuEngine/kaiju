package content_database

import (
	"bytes"
	"testing"
)

func TestAnimationImportAndSave(t *testing.T) {
	root, dir := newConfigFS(t)
	cache := New()
	bad := []byte(`{"name":"Test","duration":-1}`)
	valid := []byte(`{"name":"Test","duration":1}`)
	writeFile(t, dir, "Imports/Broken.kanim", bad)
	if _, err := PlanProjectImport(root, "Imports/Broken.kanim", ""); err == nil {
		t.Fatal("malformed clip was accepted for import")
	}
	if _, err := Import(root.FullPath("Imports/Broken.kanim"), root, &cache, ""); err == nil || root.FileExists("Content/Broken.kanim") {
		t.Fatal("broken drop polluted Content", err)
	}
	writeFile(t, dir, "Content/Broken.kanim", bad)
	if _, err := Import(root.FullPath("Content/Broken.kanim"), root, &cache, ""); err == nil {
		t.Fatal("invalid native clip was indexed")
	}
	writeFile(t, dir, "Imports/Time.kanim", valid)
	plan, err := PlanProjectImport(root, "Imports/Time.kanim", "")
	if err != nil || plan.Kind != "Animation" {
		t.Fatal(plan, err)
	}
	id, err := CreateDocumentAt(root, &cache, "Content/Time.kanim", valid)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range [][]byte{[]byte(`{"name":"Test","duration":0.25}`), valid} {
		if err := cache.WriteDocument(root, id.Id(), value); err != nil {
			t.Fatal(err)
		}
		if err := cache.WriteDocument(root, id.Id(), bad); err == nil {
			t.Fatal("invalid clip replaced saved asset")
		}
		fresh, err := ReadSources(root)
		if err != nil {
			t.Fatal(err)
		}
		cc, err := fresh.Read(id.Id())
		if err != nil || cc.Config.Type != "Animation" || cc.Path != "Content/Time.kanim" {
			t.Fatal(cc, err)
		}
		got, err := root.ReadFile(cc.ContentPath())
		if err != nil || !bytes.Equal(got, value) {
			t.Fatal(string(got), err)
		}
	}
}
