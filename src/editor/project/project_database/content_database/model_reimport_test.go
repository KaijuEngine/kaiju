package content_database

import (
	"bytes"
	"path"
	"testing"

	pfs "kaijuengine.com/editor/project/project_file_system"
)

func TestReviewBlenderExport(t *testing.T) {
	root, src := newMockMeshImportFileSystem(t)
	writeFile(t, root.Name(), pfs.ProjectConfigFile, []byte("{}"))
	cache := New()
	source := path.Join(src, "monkey.glb")
	destination := "Content/Models/Ape.glb"
	p, err := PlanProjectImport(root, source, destination)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := p.Commit(t.Context(), &cache)
	if err != nil {
		t.Fatal(err)
	}
	cc := entries[0]
	opts := ModelOptions{Source: source, Material: "shared"}
	plan, diff, err := PlanModelReimport(root, cc, opts)
	if err != nil || len(diff.Materials) == 0 || diff.SourceChanged || len(diff.Removed) > 0 {
		t.Fatal(err, diff)
	}
	entries, err = plan.Commit(t.Context(), &cache)
	if err != nil {
		t.Fatal(err)
	}
	next := entries[0]
	if next.Id() != cc.Id() || next.Config.Mesh.ReimportSource != source {
		t.Fatal(next)
	}
	for _, part := range next.Config.Mesh.Submeshes {
		if part.Material != "shared" {
			t.Fatal(part)
		}
	}
	original, err := root.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	plan, _, err = PlanModelReimport(root, next, ModelOptions{})
	if err != nil {
		t.Fatal(err)
	}
	changed := append(original, ' ')
	writeFile(t, root.Name(), destination, changed)
	if _, err := plan.Commit(t.Context(), &cache); err == nil {
		t.Fatal("concurrent source write lost")
	}
	if after, err := root.ReadFile(destination); err != nil || !bytes.Equal(after, changed) {
		t.Fatal("concurrent edit overwritten", err)
	}
	if _, err := PlanProjectImport(root, source, destination); err == nil {
		t.Fatal("ordinary import accepted replacement")
	}
}
