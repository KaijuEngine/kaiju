package build_dialog

import (
	"errors"
	"runtime"

	"kaijuengine.com/localization"
)

type Action string

const (
	Build   Action = "build"
	Open    Action = "open"
	BuildTo Action = "buildTo"
	Run     Action = "run"
)

type Request struct {
	Platform, Mode string
	Action         Action
	OutputDir      string
	RetryID        string
}

type target struct {
	ID, Label, Unavailable string
}

func targets(host string) []target { return localizedTargets(host, nil) }
func localizedTargets(host string, m *localization.Messages) []target {
	all := []target{
		{ID: "windows", Label: "Windows"},
		{ID: "linux", Label: "Linux"},
		{ID: "darwin", Label: "Mac"},
		{ID: "android", Label: "Android"},
		{ID: "ios", Label: "iOS"},
		{ID: "xbox", Label: "Xbox"},
		{ID: "web", Label: "Web"},
	}
	if host == "darwin" {
		all = append(all, target{ID: "ios-simulator", Label: m.Label("editor.dialog.simulator", "iOS Simulator")})
	}
	current := 0
	for i := range all {
		t := &all[i]
		switch t.ID {
		case "windows", "linux", "darwin":
			if t.ID == host {
				current = i
			} else {
				if m != nil {
					t.Unavailable = m.Format("editor.dialog.buildOn", localization.Args{"os": t.Label})
				} else {
					t.Unavailable = "build on " + t.Label
				}
			}
		case "android":
			if host != "windows" {
				t.Unavailable = m.Label("editor.dialog.windows", "requires Windows")
			}
		case "ios":
			if host != "darwin" {
				t.Unavailable = m.Label("editor.dialog.mac", "requires macOS and Xcode")
			}
		}
	}
	first := all[current]
	copy(all[1:current+1], all[:current])
	all[0] = first
	return all
}

const xboxMessage = "Kaiju works on Xbox. To build for Xbox, you need to integrate the Xbox platform code into your project."

func (r Request) Validate() error {
	return r.validate(runtime.GOOS)
}

// ValidateForDisplay keeps interactive feedback separate from automation errors.
func (r Request) ValidateForDisplay(m *localization.Messages) error {
	return r.validateLocalized(runtime.GOOS, m)
}

func (r Request) IsIOS() bool {
	return r.Platform == "ios" || r.Platform == "ios-simulator"
}

func (r Request) validate(host string) error { return r.validateLocalized(host, nil) }
func (r Request) validateLocalized(host string, m *localization.Messages) error {
	if r.Action != Build && r.Action != Open && r.Action != BuildTo && r.Action != Run {
		return errors.New(m.Label("editor.build.unknownAction", "unknown build action"))
	}
	if r.Mode != "debug" && r.Mode != "release" {
		return errors.New(m.Label("editor.build.chooseMode", "choose Debug or Release"))
	}
	for _, t := range localizedTargets(host, m) {
		if t.ID != r.Platform {
			continue
		}
		switch {
		case t.Unavailable != "":
			return errors.New(t.Label + " (" + t.Unavailable + ")")
		case t.ID == "xbox":
			return errors.New(m.Label("editor.dialog.xbox", xboxMessage))
		case t.ID == "web" && (r.Mode != "release" || r.Action == Run):
			return errors.New(m.Label("editor.dialog.webHelp", "Web supports Release only. Run the export using a local web server."))
		case t.ID == "android" && r.Mode == "release" && r.Action == Run:
			return errors.New(m.Label("editor.dialog.signAPK", "Sign the Release APK before deploying it. Use Debug to run on a device."))
		}
		return nil
	}
	return errors.New(m.Label("editor.build.unknownPlatform", "unknown build platform"))
}
