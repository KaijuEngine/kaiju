package project

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestIOSPersonalTeam(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Xcode command line")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("PROFILE", filepath.Join(dir, "profile"))
	// Simulate an account visible only to the Xcode app on first use.
	for name, body := range map[string]string{
		"xcodebuild": `if [ ! -f "$PROFILE" ]; then echo 'No Accounts: No profiles for test'; exit 65; fi`,
		"open":       `[ "$1" = "-g" ] && [ "$2" = "-a" ] && [ "$3" = "Xcode" ] && [ "$4" = "$PROFILE.xcodeproj" ] && echo signed > "$PROFILE"`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	target := iosTarget{Name: "profile", Mode: "Debug", Team: "XY12345678", SDK: "iphoneos"}
	if err := target.buildApp(dir, dir, ""); err == nil || !strings.Contains(err.Error(), "Signing & Capabilities") {
		t.Fatal("Build must not launch Xcode", err)
	}
	if err := target.buildApp(dir, dir, "1234"); err != nil {
		t.Fatal(err)
	}
}

func TestIOSBridgeOverlay(t *testing.T) {
	p := guidProject(t)
	dir := t.TempDir()
	overlay, err := p.iosOverlay(dir)
	if err != nil || overlay == "" || p.FileSystem().Exists("src/main.ios.go") {
		t.Fatal("expected a build-only bridge", overlay, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "main.ios.go"))
	if err != nil || !strings.Contains(string(data), "//export KaijuStart") {
		t.Fatal("missing UIKit callbacks", err)
	}
	guidWrite(t, p, "src/main.ios.go", "custom bridge")
	if overlay, err = p.iosOverlay(dir); err != nil || overlay != "" || guidRead(t, p, "src/main.ios.go") != "custom bridge" {
		t.Fatal("custom bridge replaced", overlay, err)
	}
}

func TestIOSConfigurations(t *testing.T) {
	s := Settings{Name: "My Game!"}
	target, err := s.iosTarget(IOSBuildOptions{}, nil)
	if err != nil || target.Name != "My-Game" || target.Mode != "Release" || !slices.Contains(target.xcodeArgs("a b", "out", ""), "CODE_SIGNING_ALLOWED=NO") {
		t.Fatal(target, err)
	}
	options := IOSBuildOptions{Run: true}
	if _, err = s.iosTarget(options, nil); err == nil {
		t.Fatal("unsigned device launch")
	}
	options.Team = "XY12345678"
	for _, id := range []string{"", "a", "bad id.example", "com.\ngame", "com.$(NAME)"} {
		s.IOS.BundleID = id
		if _, err = s.iosTarget(options, nil); err == nil {
			t.Fatal("accepted", id)
		}
	}
	s.IOS.BundleID = "org.example.My-Game"
	target, err = s.iosTarget(options, []string{"debug"})
	args := target.xcodeArgs("a b", "out", "1234")
	if err != nil || target.Mode != "Debug" || !slices.Contains(args, "platform=iOS,id=1234") || !slices.Contains(args, "-allowProvisioningUpdates") {
		t.Fatal(args, err)
	}
	options.Simulator = true
	target, err = s.iosTarget(options, nil)
	if err != nil || target.Team != "" || target.SDK != "iphonesimulator" {
		t.Fatal(target, err)
	}
}

func TestIOSDeviceSelection(t *testing.T) {
	raw := []byte(`[
		{"platform":"com.apple.platform.macosx","available":true,"identifier":"mac"},
		{"platform":"com.apple.platform.iphoneos","available":false,"identifier":"offline"},
		{"platform":"com.apple.platform.iphoneos","simulator":true,"available":true,"identifier":"sim"},
		{"platform":"com.apple.platform.iphoneos","available":true,"name":"Pad","identifier":"one"},
		{"platform":"com.apple.platform.iphoneos","available":true,"name":"Phone","identifier":"two"}
	]`)
	for input, want := range map[string]string{"": "", "offline": "", "Pad": "one", "two": "two", "mac": "", "sim": ""} {
		got, err := selectIOSDevice(raw, input)
		if got != want || (err != nil) != (want == "") {
			t.Errorf("%q: %s %v", input, got, err)
		}
	}
}
