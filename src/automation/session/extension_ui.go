package session

import (
	"errors"
	"fmt"
	"slices"
)

// ExtensionUI is declarative. Only the live editor may initiate callbacks.
// Inline markup travels with the approved and pinned Lua source.
type ExtensionUI struct {
	Menu        string   `json:"menu,omitempty"`
	ContextMenu bool     `json:"contextMenu,omitempty"`
	Inspector   bool     `json:"inspector,omitempty"`
	Workspace   string   `json:"workspace,omitempty"`
	HTML        string   `json:"-"`
	CSS         string   `json:"-"`
	Viewport    bool     `json:"viewport,omitempty"`
	Events      []string `json:"events,omitempty"`
}

func parseExtensionUI(raw any, handler bool) (ExtensionUI, error) {
	var ui ExtensionUI
	fields, ok := raw.(Args)
	if !ok {
		return ui, errors.New("ui must be a table")
	}
	for key, value := range fields {
		switch key {
		case "menu", "workspace", "html", "css":
			s, ok := value.(string)
			if !ok || ((key == "menu" || key == "workspace") && !toolName().MatchString(s)) {
				return ui, fmt.Errorf("invalid ui.%s", key)
			}
			switch key {
			case "menu":
				ui.Menu = s
			case "workspace":
				ui.Workspace = s
			case "html":
				ui.HTML = s
			case "css":
				ui.CSS = s
			}
		case "contextMenu", "inspector", "viewport":
			b, ok := value.(bool)
			if !ok {
				return ui, fmt.Errorf("ui.%s must be a boolean", key)
			}
			switch key {
			case "contextMenu":
				ui.ContextMenu = b
			case "inspector":
				ui.Inspector = b
			case "viewport":
				ui.Viewport = b
			}
		case "events":
			items, ok := value.([]any)
			if !ok {
				return ui, errors.New("ui.events must be an array of event names")
			}
			for _, item := range items {
				name, _ := item.(string)
				switch name {
				case "selectionChanged", "contentSaved", "actionExecuted":
				default:
					return ui, fmt.Errorf("unsupported editor event %q", name)
				}
				if slices.Contains(ui.Events, name) {
					return ui, fmt.Errorf("duplicate editor event %q", name)
				}
				ui.Events = append(ui.Events, name)
			}
		default:
			return ui, fmt.Errorf("unknown ui field %q", key)
		}
	}
	if (ui.Workspace == "") != (ui.HTML == "") {
		return ui, errors.New("ui.workspace and ui.html must be supplied together")
	}
	if (ui.Viewport || ui.Workspace != "" || len(ui.Events) > 0) && !handler {
		return ui, errors.New("workspace, viewport and events require an onEvent function")
	}
	return ui, ValidateExtensionPanel(ui.HTML, ui.CSS)
}
