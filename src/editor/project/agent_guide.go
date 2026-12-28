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

// Preserve instructions supplied by the project template.
func (p *Project) createAgentGuide() error {
	f, err := p.fileSystem.OpenFile("AGENTS.md", os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0644)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = io.WriteString(f, agentGuide)
	return errors.Join(err, f.Close())
}
