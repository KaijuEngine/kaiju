package build_dialog

import (
	"errors"
	"runtime"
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

func targets(host string) []target {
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
		all = append(all, target{ID: "ios-simulator", Label: "iOS Simulator"})
	}
	current := 0
	for i := range all {
		t := &all[i]
		switch t.ID {
		case "windows", "linux", "darwin":
			if t.ID == host {
				current = i
			} else {
				t.Unavailable = "build on " + t.Label
			}
		case "android":
			if host != "windows" {
				t.Unavailable = "requires Windows"
			}
		case "ios":
			if host != "darwin" {
				t.Unavailable = "requires macOS and Xcode"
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

func (r Request) IsIOS() bool {
	return r.Platform == "ios" || r.Platform == "ios-simulator"
}

func (r Request) validate(host string) error {
	if r.Action != Build && r.Action != Open && r.Action != BuildTo && r.Action != Run {
		return errors.New("unknown build action")
	}
	if r.Mode != "debug" && r.Mode != "release" {
		return errors.New("choose Debug or Release")
	}
	for _, t := range targets(host) {
		if t.ID != r.Platform {
			continue
		}
		switch {
		case t.Unavailable != "":
			return errors.New(t.Label + " (" + t.Unavailable + ")")
		case t.ID == "xbox":
			return errors.New(xboxMessage)
		case t.ID == "web" && (r.Mode != "release" || r.Action == Run):
			return errors.New("Web supports Release only. Run the export using a local web server.")
		case t.ID == "android" && r.Mode == "release" && r.Action == Run:
			return errors.New("Sign the Release APK before deploying it. Use Debug to run on a device.")
		}
		return nil
	}
	return errors.New("unknown build platform")
}
