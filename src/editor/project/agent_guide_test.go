package project

import (
	"errors"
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
			if err := p.createAgentGuide(); err != nil {
				t.Fatal(err)
			}
			want := AgentGuide()
			if existing == "AGENTS.md" {
				want = "template"
			}
			data, err := root.ReadFile("AGENTS.md")
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != want {
				t.Error("unexpected AGENTS.md contents")
			}
			data, err = root.ReadFile("CLAUDE.md")
			if existing == "CLAUDE.md" {
				if err != nil || string(data) != "template" {
					t.Errorf("template CLAUDE.md was not preserved: %v", err)
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				t.Errorf("expected CLAUDE.md to be absent, got error %v", err)
			}
		})
	}
}
