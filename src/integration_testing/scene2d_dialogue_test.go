//go:build editor && debug

package integration_testing

import (
	"fmt"
	"path/filepath"
	"testing"
)

// Prepare the screen before creating the Stage. Each invocation starts a new
// session to check what UI Studio actually wrote to the project.
func checkDialogue(t *testing.T, root, scripts string, run func(string, ...string)) {
	t.Helper()
	for _, op := range []string{"create", "edit", "restore", "check"} {
		run("", "run", filepath.Join(scripts, "dialogue.lua"), "--params", fmt.Sprintf(`{"op":%q}`, op), "--project", root, "--allow-save")
	}
}
