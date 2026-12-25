package editor_settings

import (
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/platform/filesystem"
)

func TestLastBuildMode(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APPDATA", filepath.Join(root, "Roaming"))
	dir, err := filesystem.GameDirectory()
	if err != nil {
		t.Fatal(err)
	}
	if rel, err := filepath.Rel(root, dir); err != nil || !filepath.IsLocal(rel) {
		t.Fatal("settings path is outside the test directory")
	}
	var first, reopened Settings
	if err := first.Load(); err != nil || first.LastBuildMode != "debug" {
		t.Fatal(first.LastBuildMode, err)
	}
	first.LastBuildMode = "release"
	if err := first.Save(); err != nil {
		t.Fatal(err)
	}
	if err := reopened.Load(); err != nil || reopened.LastBuildMode != "release" {
		t.Fatal(reopened.LastBuildMode, err)
	}
}

func TestRecentProjectsAcrossWindows(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APPDATA", filepath.Join(root, "Roaming"))
	dir, err := filesystem.GameDirectory()
	if err != nil {
		t.Fatal(err)
	}
	if rel, err := filepath.Rel(root, dir); err != nil || !filepath.IsLocal(rel) {
		t.Fatal("settings path is outside the test directory")
	}
	var first, second Settings
	project := func(name string) string { return filepath.Join(root, name) }
	for _, s := range []*Settings{&first, &second} {
		if err := s.Load(); err != nil {
			t.Fatal(err)
		}
	}
	for i, name := range []string{"One", "Two", "Three", "Four", "Five", "Six", "tWo"} {
		s := []*Settings{&first, &second}[i%2]
		if err := s.AddRecentProject(project(name)); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want ...string) {
		t.Helper()
		for i := range want {
			want[i] = project(want[i])
		}
		got, err := ReadRecentProjects(dir)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("history = %v, %v; want %v", got, err, want)
		}
	}
	second.ShowGrid = !second.ShowGrid
	if err := second.Save(); err != nil {
		t.Fatal(err)
	}
	check("tWo", "Six", "Five", "Four", "Three")
	if err := second.RemoveRecentProject(project("FIVE")); err != nil {
		t.Fatal(err)
	}
	check("tWo", "Six", "Four", "Three")
	done := make(chan error, 2)
	go func() { done <- first.AddRecentProject(project("A")) }()
	go func() { done <- second.AddRecentProject(project("B")) }()
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	got, err := ReadRecentProjects(dir)
	if err != nil || len(got) != 5 || !slices.Contains(got[:2], project("A")) || !slices.Contains(got[:2], project("B")) {
		t.Fatalf("lost concurrent update: %v, %v", got, err)
	}
}
