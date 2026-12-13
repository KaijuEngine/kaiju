package project

import (
	_ "embed"
	"errors"
	"io"
	"os"
)

//go:embed agent_guide.md
var agentGuide string

// AgentGuide is the offline CLI guide and the starting point for new games.
func AgentGuide() string { return agentGuide }

// Templates may already have their own instructions. Once created these files
// belong to the project, so opening or upgrading a game never regenerates them.
func (p *Project) createAgentGuides() error {
	write := func(name, body string) error {
		f, err := p.fileSystem.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0644)
		if errors.Is(err, os.ErrExist) {
			return nil
		}
		if err != nil {
			return err
		}
		_, err = io.WriteString(f, body)
		return errors.Join(err, f.Close())
	}
	if err := write("AGENTS.md", agentGuide); err != nil {
		return err
	}
	return write("CLAUDE.md", "# Kaiju game project\n\n@AGENTS.md\n")
}
