package project

import (
	"os"
	"strings"
	"testing"
)

func TestProjectAgentGuides(t *testing.T) {
	for _, rule := range []string{"Mandatory authoring requirements", "Material Studio", "explicit user approval", "kaiju validate --project DIR", "project.validate", "Round-trip", "editable/total material counts"} {
		if !strings.Contains(AgentGuide(), rule) {
			t.Errorf("missing project authoring requirement %q", rule)
		}
	}
	for _, existing := range []string{"", "AGENTS.md", "CLAUDE.md"} {
		t.Run("preserve_"+existing, func(t *testing.T) {
			var p Project
			root, err := os.OpenRoot(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			p.fileSystem.Root = root
			if existing != "" {
				if err := root.WriteFile(existing, []byte("template"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			if err := p.createAgentGuides(); err != nil {
				t.Fatal(err)
			}
			for _, file := range []string{"AGENTS.md", "CLAUDE.md"} {
				data, err := root.ReadFile(file)
				if err != nil || len(data) == 0 {
					t.Fatalf("%s missing or empty: %v", file, err)
				}
				if file == existing && string(data) != "template" {
					t.Fatalf("overwrote %s", file)
				}
				if file != existing && file == "AGENTS.md" && string(data) != AgentGuide() {
					t.Fatal("project instructions differ from CLI guide")
				}
			}
		})
	}
}
