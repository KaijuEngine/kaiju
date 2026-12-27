package integration_testing

import (
	"os"
	"path/filepath"
)

// capturePath preserves the launch directory default for existing test runners.
func capturePath(name string) string {
	root := os.Getenv("KAIJU_ENGINE_CACHE")
	if root == "" {
		root = ".cache"
	}
	return filepath.Join(root, name)
}
