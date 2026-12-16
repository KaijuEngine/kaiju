package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

// RunExtensionEvent is host-only. No MCP operation or Lua API can synthesize
// a user gesture. Passive callbacks never commit an editor transaction.
func (s Session) RunExtensionEvent(ctx context.Context, p *PreparedExtension, event Args) (Args, error) {
	if s.Mode != "editor" || p == nil || s.Tools == nil || s.Tools.tool(p.tool.Name) != p.tool {
		return nil, errors.New("extension is no longer active")
	}
	kind, _ := event["kind"].(string)
	ui := p.tool.UI
	interactive := kind == "panel" || kind == "viewport"
	if !(kind == "panel" && ui.Workspace != "" || (kind == "draw" || kind == "viewport") && ui.Viewport || slices.Contains(ui.Events, kind)) {
		return nil, fmt.Errorf("extension has not subscribed to %q", kind)
	}
	c := compileCatalog(s.catalogOperations())
	b := s.Begin(ctx)
	value, err := p.tool.invoke(ctx, c, Args{"event": event}, func(name string, a Args) (any, error) {
		switch name {
		case "session":
			return Args{"apiVersion": 1, "mode": s.Mode, "capabilities": s.Capabilities}, nil
		case "supports":
			return slices.Contains(s.Capabilities, fmt.Sprint(a["name"])), nil
		case "help":
			q, _ := a["query"].(string)
			return s.Help(q), nil
		case "operations.describe":
			return s.describeOperation(a)
		case "extensions.list", "extensions.describe":
			return s.Tools.inspectExtension(name, a)
		}
		if !interactive && c.effects[name] != Read {
			return nil, fmt.Errorf("%s is read-only, cannot call %s", kind, name)
		}
		return b.Call(name, a)
	})
	if err != nil {
		return nil, err
	}
	result, ok := value.(Args)
	if !ok && value != nil {
		return nil, errors.New("onEvent must return a table or nil")
	}
	if overlay, exists := result["overlay"]; exists {
		if kind != "draw" && kind != "viewport" {
			return nil, errors.New("only viewport callbacks may draw an overlay")
		}
		if _, err := ParseViewportOverlay(overlay); err != nil {
			return nil, err
		}
	}
	if message, exists := result["message"]; exists {
		if text, ok := message.(string); !ok || len(text) > 1024 {
			return nil, errors.New("expected a message of at most 1 KiB")
		}
	}
	if prefs, exists := result["preferences"]; exists {
		if !interactive {
			return nil, errors.New("only user interactions may change preferences")
		}
		if err := ValidateExtensionPreferences(prefs); err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if interactive {
		if s.Tools.tool(p.tool.Name) != p.tool {
			return nil, errors.New("extension changed during callback")
		}
		if err := b.Commit(); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// Preferences are small, flat, JSON-compatible values. Validate before a
// callback commits edits and again when loading a user-edited file.
func ValidateExtensionPreferences(value any) error {
	prefs, ok := value.(Args)
	if !ok || prefs == nil || len(prefs) > 64 {
		return errors.New("preferences must have at most 64 entries")
	}
	for key, v := range prefs {
		if !toolName().MatchString(key) {
			return fmt.Errorf("invalid preference key %q", key)
		}
		switch v.(type) {
		case string, bool, int64, float64:
		default:
			return fmt.Errorf("preference %q must be a string, number or boolean", key)
		}
	}
	if data, err := json.Marshal(prefs); err != nil || len(data) > 16384 {
		return errors.New("preferences exceed 16 KiB or contain an invalid number")
	}
	return nil
}
