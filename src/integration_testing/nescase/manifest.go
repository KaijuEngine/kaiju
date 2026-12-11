// Package nescase defines the shared, renderer-independent NES capture protocol.
package nescase

import (
	"encoding/hex"
	"fmt"
	"io/fs"
	"math"
	"regexp"
	"strings"
)

const StylesheetSHA256 = "566f9d53f7d651de7069d37ff056bd701752713054afa580a9bd9e9e9864e2d3"

type Font struct {
	Family        string `json:"family"`
	Source        string `json:"source"`
	License       string `json:"license"`
	SHA256        string `json:"sha256,omitempty"`
	LicenseSHA256 string `json:"licenseSHA256,omitempty"`
}
type Action struct {
	Op     string  `json:"op"`
	Target string  `json:"target,omitempty"`
	Key    string  `json:"key,omitempty"`
	Value  any     `json:"value,omitempty"`
	X      float64 `json:"x,omitempty"`
	Y      float64 `json:"y,omitempty"`
	Width  int     `json:"width,omitempty"`
	Height int     `json:"height,omitempty"`
}
type Case struct {
	ID        string   `json:"id"`
	HTML      string   `json:"html"`
	Width     int      `json:"width"`
	Height    int      `json:"height"`
	DPR       float64  `json:"dpr"`
	ClockMS   float64  `json:"clockMs"`
	Actions   []Action `json:"actions"`
	Measure   []string `json:"measure"`
	Reference string   `json:"reference"`
}
type Manifest struct {
	Schema           int    `json:"schema"`
	Stylesheet       string `json:"stylesheet"`
	StylesheetSHA256 string `json:"stylesheetSHA256"`
	Font             Font   `json:"font"`
	Capabilities     string `json:"capabilities"`
	Cases            []Case `json:"cases"`
}

func (m Manifest) Validate() error {
	seen := map[string]bool{}
	for _, c := range m.Cases {
		if seen[c.ID] {
			return fmt.Errorf("duplicate case ID %q", c.ID)
		}
		seen[c.ID] = true
	}
	if m.Schema != 1 || len(m.Cases) == 0 {
		return fmt.Errorf("schema must be 1 and cases must not be empty")
	}
	switch m.Capabilities {
	case "kaiju-nes-chromium-v1":
		if !safePath(m.Stylesheet) || m.StylesheetSHA256 != StylesheetSHA256 {
			return fmt.Errorf("stylesheet differs from pinned NES source")
		}
		if m.Font.Family != "Press Start 2P" {
			return fmt.Errorf("NES suite requires Press Start 2P")
		}
	case "standalone-html":
		if m.Stylesheet != "" || m.StylesheetSHA256 != "" {
			return fmt.Errorf("standalone HTML supplies its own CSS")
		}
		// A family doubles as the basename for the engine font atlas.
		if !safePath(m.Font.Family) || strings.Contains(m.Font.Family, "/") || strings.TrimSpace(m.Font.Family) == "" {
			return fmt.Errorf("invalid standalone font family")
		}
	default:
		return fmt.Errorf("unknown capabilities %q", m.Capabilities)
	}
	if !safePath(m.Font.Source) || !safePath(m.Font.License) {
		return fmt.Errorf("invalid source/font/capability profile")
	}
	for _, h := range []string{m.Font.SHA256, m.Font.LicenseSHA256} {
		if h != "" && !validHash(h) {
			return fmt.Errorf("invalid font hash %q", h)
		}
	}
	for _, c := range m.Cases {
		if !regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`).MatchString(c.ID) || !safePath(c.HTML) || !safePath(c.Reference) {
			return fmt.Errorf("case %q: invalid ID, HTML or reference path", c.ID)
		}
		if c.Width <= 0 || c.Height <= 0 || c.Width > 8192 || c.Height > 8192 || c.DPR <= 0 || c.DPR > 4 || math.IsNaN(c.DPR) || math.IsInf(c.DPR, 0) || c.ClockMS < 0 || math.IsNaN(c.ClockMS) || math.IsInf(c.ClockMS, 0) {
			return fmt.Errorf("case %s: invalid viewport/DPR/clock", c.ID)
		}
		for _, a := range c.Actions {
			if a.Op == "set-checked" || a.Op == "assert-checked" {
				if _, ok := a.Value.(bool); !ok {
					return fmt.Errorf("case %s: %s requires a boolean", c.ID, a.Op)
				}
			}
			switch a.Op {
			case "hover", "down", "up", "click", "focus", "blur", "set-value", "set-checked", "assert-checked", "class-add", "class-remove", "dialog-open", "dialog-close", "scroll":
				if a.Target == "" {
					return fmt.Errorf("case %s: %s missing target", c.ID, a.Op)
				}
			case "seek":
				if n, ok := a.Value.(float64); !ok || n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
					return fmt.Errorf("case %s: seek requires a nonnegative millisecond time", c.ID)
				}
			case "key":
				if a.Key == "" {
					return fmt.Errorf("case %s: missing key", c.ID)
				}
			case "resize":
				if a.Width <= 0 || a.Height <= 0 || a.Width > 8192 || a.Height > 8192 {
					return fmt.Errorf("case %s: invalid resize", c.ID)
				}
			default:
				return fmt.Errorf("case %s: unknown action %q", c.ID, a.Op)
			}
		}
	}
	return nil
}
func safePath(p string) bool {
	return p != "" && fs.ValidPath(p) && p != "." && !strings.ContainsAny(p, `\:`)
}
func validHash(h string) bool {
	b, e := hex.DecodeString(h)
	return e == nil && len(b) == 32 && h == strings.ToLower(h)
}
