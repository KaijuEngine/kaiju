// Package crashreport collects a short diagnostic history for a separate
// desktop crash reporter. Do not put user data in breadcrumb labels.
package crashreport

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const (
	GitHub = "github"
	HTTPS  = "https"
)

type Config struct {
	Destination string
	Target      string
	Version     string
	Debug       bool
	Hardware    bool
	Logs        bool
	Restart     bool
}

// Game is set by the generated project configuration, never by editor projects
// opened in a running editor.
var Game Config

// Revision is set at link time for packaged desktop games.
var Revision string

var repository = regexp.MustCompile("^[a-zA-Z0-9][-a-zA-Z0-9]{0,38}/[a-zA-Z0-9_.-]{1,100}$")

func (c Config) Validate() error {
	switch c.Destination {
	case "":
		return nil
	case GitHub:
		if repository.MatchString(c.Target) && path.Base(c.Target) != "." && path.Base(c.Target) != ".." {
			return nil
		}
		return errors.New("enter a GitHub repository as owner/repository")
	case HTTPS:
		u, err := url.Parse(c.Target)
		if err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(c.Target, "?# \t\r\n\\") && len(c.Target) <= 1024 {
			return nil
		}
		return errors.New("enter an HTTPS URL without credentials, query or fragment")
	}
	return errors.New("unknown crash reporting destination")
}

type Report struct {
	Schema      int      `json:"schemaVersion"`
	ID          string   `json:"reportId"`
	Application string   `json:"application"`
	Version     string   `json:"version,omitempty"`
	Build       string   `json:"build,omitempty"`
	Platform    string   `json:"platform"`
	GPU         string   `json:"gpu,omitempty"`
	Uptime      int64    `json:"uptimeSeconds"`
	Error       string   `json:"error"`
	Fingerprint string   `json:"fingerprint"`
	Stack       []string `json:"stackTrace,omitempty"`
	Breadcrumbs []string `json:"breadcrumbs,omitempty"`
	Comment     string   `json:"comment,omitempty"`
}

func clean(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > limit {
		s = strings.ToValidUTF8(s[:limit], "")
	}
	return strings.ReplaceAll(s, "\x00", "")
}

func newReport(app string, c Config, rev string) Report {
	return Report{Schema: 1, ID: rand.Text(), Application: clean(app, 80), Version: clean(c.Version, 48), Build: clean(rev, 16), Platform: runtime.GOOS + "/" + runtime.GOARCH}
}

// Extract source locations only. Panic strings, argument values, arbitrary
// function names, absolute paths and other goroutines may contain secrets.
var location = regexp.MustCompile(`^\s+(.+\.go):([0-9]{1,9})(?:\s|$)`)
var filename = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,80}\.go$`)

func (r *Report) diagnose(raw string) {
	r.Error = "Unhandled panic"
	first, _, _ := strings.Cut(raw, "\n")
	for _, reason := range []string{
		"index out of range", "slice bounds out of range", "invalid memory address or nil pointer dereference",
		"integer divide by zero", "concurrent map writes", "concurrent map read and map write",
		"stack overflow", "out of memory", "all goroutines are asleep", "send on closed channel",
		"assignment to entry in nil map", "Engine startup failed", "Render thread failed", "Test crash report",
	} {
		if strings.Contains(first, reason) {
			r.Error = reason
			break
		}
	}
	if r.Error == "Unhandled panic" && strings.HasPrefix(first, "fatal error:") {
		r.Error = "Fatal runtime error"
	}
	for _, line := range strings.Split(raw, "\n") {
		if len(r.Stack) > 0 && (line == "" || strings.HasPrefix(line, "created by ") || strings.HasPrefix(line, "goroutine ")) {
			break
		}
		if m := location.FindStringSubmatch(line); m != nil {
			name := path.Base(strings.ReplaceAll(m[1], "\\", "/"))
			if filename.MatchString(name) {
				r.Stack = append(r.Stack, name+":"+m[2])
			}
			if len(r.Stack) == 24 {
				break
			}
		}
	}
	sum := sha256.Sum256([]byte(r.Error + "\n" + strings.Join(r.Stack[:min(5, len(r.Stack))], "\n")))
	r.Fingerprint = fmt.Sprintf("%x", sum[:8])
}

type draft struct {
	label, notice, preview, issueURL string
	body                             []byte
}

func prepare(c Config, r Report) (draft, error) {
	if err := c.Validate(); err != nil {
		return draft{}, err
	}
	if c.Destination == HTTPS {
		b, err := json.MarshalIndent(r, "", "  ")
		return draft{label: "Send report", notice: "Send this report to " + c.Target + "?", preview: string(b), body: b}, err
	}
	if c.Destination != GitHub {
		return draft{}, errors.New("crash reporting is off")
	}
	title := fmt.Sprintf("[%s crash] %s", r.Application, r.Error)
	if len(r.Stack) > 0 {
		title += " at " + r.Stack[0]
	}
	base := "https://github.com/" + c.Target + "/issues/new?"
	summary := "## " + r.Error
	if r.Comment != "" {
		summary += "\n\n" + r.Comment
	}
	summary += "\n\n- Platform " + r.Platform
	if r.GPU != "" {
		summary += "\n- GPU " + r.GPU
	}
	if r.Version != "" {
		summary += "\n- Version " + r.Version
	}
	if r.Build != "" {
		summary += "\n- Build " + r.Build
	}
	summary += fmt.Sprintf("\n- Uptime %ds\n- Fingerprint %s", r.Uptime, r.Fingerprint)
	render := func(body string) draft {
		return draft{label: "Open GitHub draft", notice: "Opening sends the preview to GitHub. Review before publishing to " + c.Target + ".", preview: title + "\n\n" + body, issueURL: base + url.Values{"title": {title}, "body": {body}}.Encode()}
	}
	// Keep the most recent actions and the top frames within a conservative
	// encoded URL budget. The full report remains available locally.
	d := render(summary)
	if len(d.issueURL) > 2000 {
		return draft{}, errors.New("please shorten the comment for GitHub")
	}
	for i := 1; i <= max(len(r.Stack), len(r.Breadcrumbs)); i++ {
		body := summary
		if len(r.Stack) > 0 {
			body += "\n\n### Stack\n\n    " + strings.Join(r.Stack[:min(i, len(r.Stack))], "\n    ")
		}
		if len(r.Breadcrumbs) > 0 {
			body += "\n\n### Recent activity (UTC)\n\n    " + strings.Join(r.Breadcrumbs[max(0, len(r.Breadcrumbs)-i):], "\n    ")
		}
		next := render(body)
		if len(next.issueURL) > 2000 {
			break
		}
		d = next
	}
	return d, nil
}

func deliver(c Config, d draft) error {
	if c.Destination == GitHub {
		return openDraft(d.issueURL)
	}
	if c.Destination != HTTPS || c.Validate() != nil || len(d.body) == 0 || len(d.body) > 256<<10 {
		return errors.New("invalid crash report")
	}
	client := http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Post(c.Target, "application/json", bytes.NewReader(d.body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("server returned HTTP %d", resp.StatusCode)
	}
	return nil
}
