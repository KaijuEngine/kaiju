package scripting_workspace

import (
	"strings"

	"kaijuengine.com/localization"
)

// Keep the live session's Lua examples intact. Only localize the descriptions
// in the editor, leaving the CLI, MCP and project-defined operations alone.
func referenceUsage(m *localization.Messages, name, usage string) string {
	if m.Locale() == "" {
		return usage
	}
	// The examples may include spaces, tables, and function bodies.
	end := ") "
	switch name {
	case "viewport.configure":
		end = "} "
	case "history":
		end = "). "
	}
	i := strings.Index(usage, end)
	if i < 0 {
		return usage
	}
	call := usage[:i+1]
	switch name {
	case "params":
		return m.FormatLabel("editor.studio.reference.params", "{call} returns the JSON inputs supplied to execute or CLI --params.", localization.Args{"call": call})
	case "render.capture":
		tail, ok := strings.CutPrefix(usage[i+1:], " or ")
		j := strings.Index(tail, ") ")
		if !ok || j < 0 {
			return usage
		}
		test := tail[:j+1]
		return m.FormatLabel("editor.studio.reference.capture", "{call} or {test} requests one PNG after commit.", localization.Args{"call": call, "test": test})
	case "viewport.display":
		return m.FormatLabel("editor.studio.reference.display", "{call} returns configured and effective display settings. Lighting suspends Stage environment overrides.", localization.Args{"call": call})
	case "viewport.configure":
		return m.FormatLabel("editor.studio.reference.configure", "{call} patches session display only. View distance 1–10000 world units for editor cameras only. Contrast auto/light/dark/custom, scale adaptive/fixed/snap, marker size 12–96 logical px, occlusion ghost/visible/occluded, background sky/neutral/custom/hidden. Helpers must be on to see markers. Enable fullQuality for full resolution and authored software GI in Stage. Capture target viewport to see changes.", localization.Args{"call": call})
	case "viewport.preset":
		return m.FormatLabel("editor.studio.reference.preset", "{call} selects editing, modeling or production for this session. Editing keeps grading but skips camera passes. Modeling removes fog, shafts and camera effects. Production restores authored passes and hides helpers and grid.", localization.Args{"call": call})
	case "viewport.reset":
		return m.FormatLabel("editor.studio.reference.reset", "{call} restores saved artist display preferences or headless editing defaults.", localization.Args{"call": call})
	case "session":
		return m.FormatLabel("editor.studio.reference.session", "{call} reports versions, project, stage and grants. Inspect session directly for the absolute project root. Use kaiju.capture.targets() for capture options.", localization.Args{"call": call})
	case "stage.save":
		return m.FormatLabel("editor.studio.reference.save", "{call} requests persistence on success, requires save permission", localization.Args{"call": call})
	case "history":
		return m.FormatLabel("editor.studio.reference.history", "{call}. Stage edits commit once per script. Use undo() or redo() separately.", localization.Args{"call": call})
	case "history.list":
		return m.FormatLabel("editor.studio.reference.list", "{call} before edits stores a private variation. list(), accept('A', optionalIDs) or discard('A') in a separate script.", localization.Args{"call": call})
	}
	return usage
}
