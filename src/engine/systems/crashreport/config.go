// Package crashreport collects a short diagnostic history for a separate
// desktop crash reporter. Do not put user data in breadcrumb labels.
package crashreport

import (
	"errors"
	"net/url"
	"path"
	"regexp"
	"strings"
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
