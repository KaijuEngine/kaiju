package session

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"kaijuengine.com/automation/scripting"
)

var extensionID = regexp.MustCompile("^[a-z][a-z0-9_-]*(\\.[a-z][a-z0-9_-]*)+$")

func ValidExtensionID(id string) bool {
	return len(id) <= 96 && extensionID.MatchString(id)
}

// PreparedExtension holds an immutable definition ready for an atomic swap.
type PreparedExtension struct {
	id   string
	tool *scriptTool
}

// PrepareExtension runs the definition without a session, transaction, or
// editor adapter. A failed update leaves the previous installation untouched.
func PrepareExtension(ctx context.Context, id, source string) (*PreparedExtension, error) {
	if !ValidExtensionID(id) {
		return nil, fmt.Errorf("invalid extension ID %q", id)
	}
	if len(source) > 65536 {
		return nil, errors.New("extension exceeds 64 KiB")
	}
	var def *scriptTool
	var failure error
	_, _, err := scripting.Run(ctx, source, compileCatalog(nil).prelude, func(op string, a Args) (any, error) {
		// Keep violations even when the definition catches them with pcall.
		if failure == nil {
			switch {
			case op != "tools.define":
				failure = fmt.Errorf("%s unavailable while loading an extension", op)
			case def != nil:
				failure = errors.New("define one tool per extension")
			default:
				def, failure = parseTool(id, source, a)
			}
		}
		return nil, failure
	})
	if err != nil {
		return nil, err
	}
	if failure != nil {
		return nil, failure
	}
	if def == nil {
		return nil, errors.New("extension must define a kaiju.editor.tool")
	}
	return &PreparedExtension{id: id, tool: def}, nil
}

func (p *PreparedExtension) Info() ToolInfo { return p.tool.snapshot() }

// InstallExtension replaces the tool with the same owner, even on rename.
// The editor manages the extension UI separately from OnRegister.
func (r *Toolbox) InstallExtension(p *PreparedExtension) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.extensions == nil {
		r.extensions = make(map[string]*scriptTool)
	}
	r.extensions[p.id] = p.tool
}

func (r *Toolbox) RemoveExtension(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.extensions, id)
}

// Tool labels never contain dots, so a session tool cannot impersonate an
// extension. Retaining the immutable pointer lets in-flight invocations finish.
func (r *Toolbox) tool(name string) *scriptTool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		def := r.extensions[name[:i]]
		if def == nil || def.Name != name {
			return nil
		}
		return def
	}
	return r.items[name]
}

func (r *Toolbox) Lookup(name string) (ToolInfo, bool) {
	def := r.tool(name)
	if def == nil {
		return ToolInfo{}, false
	}
	return def.snapshot(), true
}

// ToolInfo is a detached description suitable for building a parameter form.
// Name is the qualified invocation key. Label is the author-provided name.
type ToolInfo struct {
	ID                   string // Owner, empty for a temporary session tool.
	UI                   ExtensionUI
	Name, Label, Example string
	Parameters           map[string]Args
}

func (d *scriptTool) snapshot() ToolInfo {
	info := d.ToolInfo
	info.UI.Events = slices.Clone(d.UI.Events)
	info.Parameters = make(map[string]Args, len(d.Parameters))
	for name, p := range d.Parameters {
		info.Parameters[name] = maps.Clone(p)
	}
	return info
}

// Invocation validates form inputs and includes defaults for omitted fields.
func (i ToolInfo) Invocation(args Args) (string, error) {
	values := make(Args, len(i.Parameters))
	maps.Copy(values, args)
	if err := i.validate(values); err != nil {
		return "", err
	}
	var params []string
	for _, key := range slices.Sorted(maps.Keys(values)) {
		v := values[key]
		var literal string
		if s, ok := v.(string); ok {
			if !utf8.ValidString(s) {
				return "", fmt.Errorf("invalid UTF-8 for parameter %q", key)
			}
			literal = quoteLua(s)
		} else {
			literal = fmt.Sprintf("%#v", v)
		}
		params = append(params, fmt.Sprintf("[%q]=%s", key, literal))
	}
	return fmt.Sprintf("return kaiju.editor.run_tool(%q, {%s})", i.Name, strings.Join(params, ", ")), nil
}

// Lua accepts byte escapes, but not Go's backslash-u followed by four digits.
func quoteLua(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case unicode.IsPrint(r):
			b.WriteRune(r)
		default:
			for _, c := range []byte(string(r)) {
				fmt.Fprintf(&b, "\\x%02x", c)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}
