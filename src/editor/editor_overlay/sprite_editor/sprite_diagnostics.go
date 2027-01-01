package sprite_editor

import (
	"errors"
	"fmt"
	"strings"

	"kaijuengine.com/localization"
)

// The renderer reports canonical errors for SDK callers. Translate those errors
// at the editor boundary, leaving keys and animation names untouched.
func spriteDiagnostic(messages *localization.Messages, err error) string {
	if err == nil {
		return ""
	}
	text := err.Error()
	switch text {
	case "pixelsPerUnit must be non-negative":
		return messages.Label("editor.content.sprite.noPPU", "Pixels per unit must be zero or positive.")
	case "nine-slice borders must be non-negative":
		return messages.Label("editor.content.sprite.badBorder", "Nine-slice borders cannot be negative.")
	case "nine-slice display scale must be finite and non-negative":
		return messages.Label("editor.content.sprite.badScale", "Nine-slice scale must be finite and non-negative.")
	}
	if mode, ok := strings.CutPrefix(text, "invalid nine-slice repeat mode "); ok {
		return messages.FormatLabel("editor.content.sprite.repeat", "Unknown nine-slice repeat mode {mode}.", localization.Args{"mode": mode})
	}
	if issue := errors.Unwrap(err); issue != nil {
		if name, ok := strings.CutPrefix(text, "sprite "); ok {
			return messages.FormatLabel("editor.content.sprite.sliceIssue", "Sprite {sprite} · {issue}", localization.Args{"sprite": strings.TrimSuffix(name, ": "+issue.Error()), "issue": spriteDiagnostic(messages, issue)})
		}
	}
	if key, ok := strings.CutPrefix(text, "duplicate sprite key "); ok {
		return messages.FormatLabel("editor.content.sprite.duplicateKey", "Duplicate sprite key {key}.", localization.Args{"key": key})
	}
	if name, ok := strings.CutPrefix(text, "duplicate animation name "); ok {
		return messages.FormatLabel("editor.content.sprite.duplicateName", "Duplicate animation name {name}.", localization.Args{"name": name})
	}
	var index, x, y, width, height int
	var name, key, mode string
	if _, e := fmt.Sscanf(text, "sprite %d has empty key", &index); e == nil {
		return messages.FormatLabel("editor.content.sprite.missingKey", "Sprite {index} needs a key.", localization.Args{"index": index})
	}
	if _, e := fmt.Sscanf(text, "sprite %q has invalid bounds (%d,%d %dx%d)", &key, &x, &y, &width, &height); e == nil {
		return messages.FormatLabel("editor.content.sprite.badBounds", "Invalid bounds for sprite {key}: {bounds}.", localization.Args{"key": key, "bounds": fmt.Sprintf("(%d,%d %dx%d)", x, y, width, height)})
	}
	if _, e := fmt.Sscanf(text, "animation %d has empty name", &index); e == nil {
		return messages.FormatLabel("editor.content.sprite.unnamed", "Animation {index} needs a name.", localization.Args{"index": index})
	}
	if _, e := fmt.Sscanf(text, "animation %q has negative fps", &name); e == nil {
		return messages.FormatLabel("editor.content.sprite.badFPS", "The frame rate of animation {name} cannot be negative.", localization.Args{"name": name})
	}
	if _, e := fmt.Sscanf(text, "animation %q has invalid loop mode %q", &name, &mode); e == nil {
		return messages.FormatLabel("editor.content.sprite.badLoop", "Unknown loop mode {mode} for animation {name}.", localization.Args{"name": name, "mode": mode})
	}
	if _, e := fmt.Sscanf(text, "animation %q frame %d references unknown sprite %q", &name, &index, &key); e == nil {
		return messages.FormatLabel("editor.content.sprite.badFrame", "Animation {name}, frame {index} references missing sprite {key}.", localization.Args{"name": name, "key": key, "index": index})
	}
	return messages.Label("editor.content.sprite.invalid", "Could not validate the sprites. See the editor log.")
}
