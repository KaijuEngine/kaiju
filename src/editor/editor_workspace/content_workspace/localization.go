package content_workspace

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/localization"
)

// CategoryCaption translates built-in categories while preserving project and plugin IDs.
func CategoryCaption(m *localization.Messages, category string) string {
	switch category {
	case "Animation":
		return m.Label("editor.tab.animation", "Animation")
	case "Effect":
		return m.Label("editor.panel.effect", "Effect")
	case "Font":
		return m.Label("editor.timeline.font", "Font")
	case "Material":
		return m.Label("editor.material", "Material")
	case "Mesh":
		return m.Label("editor.mesh", "Mesh")
	case "Motion":
		return m.Label("editor.anim.motion", "Motion")
	case "Music":
		return m.Label("editor.music", "Music")
	case "Sound":
		return m.Label("editor.sound", "Sound")
	case "Stage":
		return m.Label("editor.stage", "Stage")
	case "Terrain":
		return m.Label("editor.tab.mesh-terrain", "Terrain")
	case "Texture":
		return m.Label("editor.studio.infoTexture", "Texture")
	case "RenderPass":
		return m.Label("editor.content.category.renderPass", "Render pass")
	case "Shader":
		return m.Label("editor.content.category.shader", "Shader")
	case "ShaderPipeline":
		return m.Label("editor.content.category.pipeline", "Shader pipeline")
	case "TableOfContents":
		return m.Label("editor.content.category.toc", "Table of contents")
	case "Template":
		return m.Label("editor.content.category.template", "Template")
	}
	return category
}

func inheritedSetting(messages *localization.Messages, mode string) string {
	switch mode {
	case "Enabled":
		mode = messages.Label("editor.content.enabled", "Enabled")
	case "Disabled":
		mode = messages.Label("editor.content.disabled", "Disabled")
	case "Linear":
		mode = messages.Label("editor.content.linear", "Linear")
	case "Nearest":
		mode = messages.Label("editor.content.nearest", "Nearest")
	}
	return messages.FormatLabel("editor.content.texture.inherited", "{mode} from folder settings", localization.Args{"mode": mode})
}

func contentDiagnostic(messages *localization.Messages, err error, fallback string) string {
	text := err.Error()
	if errors.Is(err, os.ErrExist) || strings.HasPrefix(text, "destination already exists: ") {
		return messages.Label("editor.content.diagnostic.exists", "An asset with this name already exists in the destination folder.")
	}
	if strings.HasPrefix(text, "manifest changed: ") || strings.HasPrefix(text, "content changed on disk") || strings.HasSuffix(text, " changed during the rename") {
		return messages.Label("editor.content.texture.changed", "The source changed. Refresh Content and try again.")
	}
	if name, ok := strings.CutPrefix(text, "invalid content name "); ok {
		return messages.FormatLabel("editor.content.diagnostic.name", "Invalid content name: {name}", localization.Args{"name": name})
	}
	if strings.HasPrefix(text, "expected an existing Content directory: ") || strings.HasPrefix(text, "invalid terrain destination: ") {
		return messages.Label("editor.content.diagnostic.folder", "Choose an existing folder under Content.")
	}
	if strings.HasPrefix(text, "enter a valid ID using letters, numbers, hyphens or underscores") {
		return messages.Label("editor.content.diagnostic.guid", "Use letters, numbers, hyphens or underscores for the ID. Keep the original file extension.")
	}
	if path, ok := strings.CutPrefix(text, "cannot change identity of "); ok {
		return messages.FormatLabel("editor.content.diagnostic.identity", "Cannot change the ID of {path}. Relink missing sources first.", localization.Args{"path": path})
	}
	var duplicate content_database.DuplicateIdError
	if errors.As(err, &duplicate) {
		return messages.FormatLabel("editor.content.guidConflict", "The ID {id} is already in use in Content.", localization.Args{"id": duplicate.Id})
	}
	if list, ok := strings.CutPrefix(text, "update these references manually before changing the ID:\n"); ok {
		refs := strings.Split(list, "\n")
		for i, ref := range refs {
			if path, ok := strings.CutSuffix(ref, " (source code)"); ok {
				refs[i] = path + " (" + messages.Label("editor.content.diagnostic.code", "source code") + ")"
			} else if stem, ok := strings.CutSuffix(ref, ", unsupported reference)"); ok {
				refs[i] = stem + ", " + messages.Label("editor.content.diagnostic.unsupported", "unsupported reference") + ")"
			}
		}
		return messages.FormatLabel("editor.content.diagnostic.references", "Update these references manually before changing the ID: {references}", localization.Args{"references": "\n" + strings.Join(refs, "\n")})
	}
	return fallback
}

// Keep the XML location and attribute names useful even in translated diagnostics.
func svgDiagnostic(messages *localization.Messages, err error) string {
	var line, column int
	if cause := errors.Unwrap(err); cause != nil {
		if _, scanErr := fmt.Sscanf(err.Error(), "SVG at %d:%d:", &line, &column); scanErr == nil {
			return messages.FormatLabel("editor.content.svg.position", "Line {line}, column {column} · {reason}", localization.Args{"line": line, "column": column, "reason": svgDiagnostic(messages, cause)})
		}
	}
	for cause := err; cause != nil; cause = errors.Unwrap(cause) {
		text := cause.Error()
		switch text {
		case "SVG exceeds 16 MiB":
			return messages.Label("editor.content.svg.large", "SVG exceeds 16 MiB")
		case "missing <svg> root", "expected a single <svg> root", "unexpected text outside <svg>":
			return messages.Label("editor.content.svg.root", "Use one svg root element.")
		case "document exceeds SVG structure limits":
			return messages.Label("editor.content.svg.structure", "Document exceeds SVG structure limits.")
		case "href must reference a local #fragment", "url() must reference a local #fragment":
			return messages.Label("editor.content.svg.local", "References must use local #fragments.")
		}
		if strings.HasPrefix(text, "invalid viewBox:") {
			return messages.Label("editor.content.svg.viewBox", "Check viewBox. Use min-x, min-y and non-negative width and height.")
		}
		if strings.HasPrefix(text, "invalid width:") || strings.HasPrefix(text, "invalid height:") {
			field, _, _ := strings.Cut(strings.TrimPrefix(text, "invalid "), ":")
			return messages.FormatLabel("editor.content.svg.length", "Use a non-negative length and a valid unit for {field}.", localization.Args{"field": field})
		}
		if name, ok := strings.CutPrefix(text, "duplicate attribute "); ok {
			return messages.FormatLabel("editor.content.svg.duplicate", "Duplicate attribute {name}.", localization.Args{"name": name})
		}
		for _, prefix := range []string{"unsupported active element ", "unsupported CSS rule ", "unsupported attribute ", "unsupported CSS function "} {
			if name, ok := strings.CutPrefix(text, prefix); ok {
				return messages.FormatLabel("editor.content.svg.unsupported", "Unsupported SVG feature: {name}", localization.Args{"name": name})
			}
		}
	}
	slog.Warn("SVG inspection", "error", err)
	return messages.Label("editor.content.svg.syntax", "Check the SVG markup and styles. See the editor log for details.")
}
