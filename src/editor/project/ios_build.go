package project

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"text/template"
	"time"

	"kaijuengine.com/editor/internal/gobuild"
	"kaijuengine.com/engine/assets/content_archive"
)

// These ship with the editor. No checkout, shell script or desktop game build
// is required to stage an iOS application.
//
//go:embed ios/main.m
var iosHost []byte

//go:embed ios/main.ios.go.txt
var iosBridge []byte

//go:embed ios/project.pbxproj
var iosProject string

type IOSBuildOptions struct {
	Team, Device, MoltenVK string
	OutputDir              string
	Simulator, Run         bool
}

type IOSBuildResult struct {
	BuildResult
	Bundle, Device string
	Simulator      bool
}

type iosTarget struct {
	Name, Bundle, Team, Mode, SDK string
	Icon                          bool
}

func (s Settings) iosTarget(options IOSBuildOptions, tags []string) (iosTarget, error) {
	name := strings.Trim(regexp.MustCompile("[^a-zA-Z0-9]+").ReplaceAllString(s.Name, "-"), "-")
	if name == "" {
		name = "Game"
	}
	t := iosTarget{Name: name, Bundle: strings.TrimSpace(s.IOS.BundleID), Mode: "Release", SDK: "iphoneos"}
	if slices.Contains(tags, "debug") {
		t.Mode = "Debug"
	}
	if options.Simulator {
		t.SDK = "iphonesimulator"
	} else {
		t.Team = strings.TrimSpace(options.Team)
		if (t.Team != "" || options.Run) && !regexp.MustCompile("^[A-Z0-9]{10}$").MatchString(t.Team) {
			return t, errors.New("enter your 10-character Apple team ID in Settings → Editor → Build tools to sign for an iPhone or iPad")
		}
	}
	if t.Bundle == "" && t.Team == "" {
		t.Bundle = "com.kaijuengine." + name
	}
	if !regexp.MustCompile("^[A-Za-z0-9-]+([.][A-Za-z0-9-]+)+$").MatchString(t.Bundle) {
		return t, errors.New("set a unique bundle identifier such as com.studio.game in Settings → Project → iOS")
	}
	return t, nil
}

func iosFramework(path, sdk string) (string, error) {
	if path == "" {
		path = os.Getenv("MOLTENVK_XCFRAMEWORK")
	}
	slice := "ios-arm64"
	if sdk == "iphonesimulator" {
		slice = "ios-arm64_x86_64-simulator"
	}
	paths := []string{path}
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		paths, err = filepath.Glob(filepath.Join(home, "VulkanSDK", "*", "iOS", "lib", "MoltenVK.xcframework"))
		if err != nil {
			return "", err
		}
		slices.Reverse(paths)
	}
	for _, dir := range paths {
		fw := filepath.Join(dir, slice, "MoltenVK.framework")
		if info, err := os.Stat(filepath.Join(fw, "MoltenVK")); err == nil && info.Mode().IsRegular() {
			return fw, nil
		}
	}
	return "", fmt.Errorf("install the Vulkan SDK iOS component or select a dynamic MoltenVK.xcframework containing %s in Settings → Editor → Build tools", slice)
}

func iosCommand(cmd *exec.Cmd) error {
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w\n%s", filepath.Base(cmd.Path), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (t iosTarget) environment() ([]string, error) {
	query := func(flag string, args ...string) (string, error) {
		cmd := exec.Command("xcrun", append([]string{"--sdk", t.SDK, flag}, args...)...)
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("select full Xcode and install the %s SDK: %w", t.SDK, err)
		}
		return strings.TrimSpace(string(out)), nil
	}
	cc, err := query("--find", "clang")
	if err != nil {
		return nil, err
	}
	root, err := query("--show-sdk-path")
	if err != nil {
		return nil, err
	}
	flags := fmt.Sprintf("-isysroot %q -target arm64-apple-ios16.0", root)
	if t.SDK == "iphonesimulator" {
		flags += "-simulator"
	}
	return append(os.Environ(), "GOOS=ios", "GOARCH=arm64", "CGO_ENABLED=1", "CC="+cc, "CGO_CFLAGS="+flags, "CGO_LDFLAGS="+flags), nil
}

// Add the standard UIKit entry point only for this build. Projects which
// already supply the bridge own that file, including any custom callbacks.
func (p *Project) iosOverlay(dir string) (string, error) {
	const path = "src/main.ios.go"
	if p.fileSystem.Exists(path) || p.fileSystem.Exists("src/main_ios.go") {
		return "", nil
	}
	source, err := filepath.Abs(p.fileSystem.FullPath(path))
	if err != nil {
		return "", err
	}
	bridge := filepath.Join(dir, "main.ios.go")
	if err = os.WriteFile(bridge, iosBridge, 0644); err != nil {
		return "", err
	}
	data, err := json.Marshal(map[string]any{"Replace": map[string]string{source: bridge}})
	if err != nil {
		return "", err
	}
	overlay := filepath.Join(dir, "overlay.json")
	return overlay, os.WriteFile(overlay, data, 0644)
}

func (t iosTarget) stage(dir, framework string) error {
	var project bytes.Buffer
	tmpl, err := template.New("project").Parse(iosProject)
	if err != nil {
		return err
	}
	if err = tmpl.Execute(&project, t); err != nil {
		return err
	}
	xcode := filepath.Join(dir, t.Name+".xcodeproj")
	if err = os.MkdirAll(xcode, 0755); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(xcode, "project.pbxproj"), project.Bytes(), 0644); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, "main.m"), iosHost, 0644); err != nil {
		return err
	}
	return iosCommand(exec.Command("ditto", framework, filepath.Join(dir, "MoltenVK.framework")))
}

func (t iosTarget) xcodeArgs(dir, products, device string) []string {
	destination := "generic/platform=iOS"
	if t.SDK == "iphonesimulator" {
		destination += " Simulator"
	} else if device != "" {
		destination = "platform=iOS,id=" + device
	}
	args := []string{"-quiet", "-project", filepath.Join(dir, t.Name+".xcodeproj"), "-scheme", t.Name,
		"-configuration", t.Mode, "-sdk", t.SDK, "-destination", destination,
		"-derivedDataPath", filepath.Join(dir, "DerivedData"), "CONFIGURATION_BUILD_DIR=" + products}
	if t.Team != "" {
		args = append(args, "-allowProvisioningUpdates")
	} else if t.SDK == "iphoneos" {
		args = append(args, "CODE_SIGNING_ALLOWED=NO")
	}
	return append(args, "build")
}

func (t iosTarget) buildApp(dir, products, device string) error {
	args := t.xcodeArgs(dir, products, device)
	build := func() error { return iosCommand(exec.Command("xcodebuild", args...)) }
	err := build()
	if err == nil || t.Team == "" {
		return err
	}
	project := filepath.Join(dir, t.Name+".xcodeproj")
	// A Personal Team can be signed into Xcode while xcodebuild reports
	// "No Accounts" for a new bundle ID. Opening the generated target lets
	// Xcode provision it. Only a device Run has permission to launch apps.
	missingProfile := func(err error) bool {
		return err != nil && strings.Contains(err.Error(), "No profiles for")
	}
	if device != "" && missingProfile(err) && strings.Contains(err.Error(), "No Accounts") {
		slog.Info("Requesting automatic signing in Xcode", "project", project)
		if openErr := iosCommand(exec.Command("open", "-g", "-a", "Xcode", project)); openErr != nil {
			return fmt.Errorf("open Xcode to set up signing: %w", openErr)
		}
		for _, delay := range []time.Duration{2 * time.Second, 5 * time.Second} {
			time.Sleep(delay)
			err = build()
			if !missingProfile(err) {
				break
			}
		}
	}
	if missingProfile(err) || (err != nil && strings.Contains(err.Error(), "No Accounts")) {
		return fmt.Errorf("check your Apple account and team in Signing & Capabilities in %s, then retry in Kaiju: %w", project, err)
	}
	return err
}

func (p *Project) BuildIOS(reader content_archive.FileReader, options IOSBuildOptions, tags []string) (IOSBuildResult, error) {
	p.buildMu.Lock()
	defer p.buildMu.Unlock()
	var result IOSBuildResult
	if runtime.GOOS != "darwin" {
		return result, errors.New("iOS builds require macOS and Xcode")
	}
	t, err := p.Settings.iosTarget(options, tags)
	if err != nil {
		return result, err
	}
	if p.Settings.EntryPointStage == "" {
		return result, errors.New("save an entry point stage before building for iOS")
	}
	if err = p.cacheDatabase.CheckConversions(); err != nil {
		return result, err
	}
	if _, err = p.fileSystem.ReadEngineFile("platform/windowing/window_ios.go"); err != nil {
		return result, fmt.Errorf("update the project runtime to an SDK with iOS support: %w", err)
	}
	env, err := t.environment()
	if err != nil {
		return result, err
	}
	framework, err := iosFramework(options.MoltenVK, t.SDK)
	if err != nil {
		return result, err
	}
	result.Bundle, result.Simulator = t.Bundle, options.Simulator
	if options.Run && !options.Simulator {
		result.Device, err = iosDevice(options.Device)
		if err != nil {
			return result, err
		}
	}
	bindings, err := p.prepareBindings(tags, env)
	if err != nil {
		return result, fmt.Errorf("prepare iOS game (AppKit launchers need //go:build darwin && !ios): %w", err)
	}
	if err = p.validateStageReferences(p.Settings.EntryPointStage, bindings); err != nil {
		return result, err
	}
	result.Revision, err = p.buildRevision()
	if err != nil {
		return result, err
	}
	dir, err := filepath.Abs(p.fileSystem.FullPath("build/ios/" + t.Mode + "-" + t.SDK))
	if err != nil {
		return result, err
	}
	t.Icon = p.fileSystem.Exists("ios/Assets.xcassets/AppIcon.appiconset")
	if err = t.stage(dir, framework); err != nil {
		return result, fmt.Errorf("stage iOS app: %w", err)
	}
	if err = p.packageTarget(reader, bindings, filepath.Join(dir, "game.dat"), archiveTarget{platform: "ios", debugConsole: t.Mode == "Debug", development: t.Mode == "Debug"}); err != nil {
		return result, err
	}
	if err = p.compileIOS(dir, env, tags, result.Revision); err != nil {
		return result, err
	}
	products := filepath.Join(dir, "Products")
	if options.OutputDir != "" {
		products, err = filepath.Abs(options.OutputDir)
		if err != nil {
			return result, err
		}
	}
	if err = t.buildApp(dir, products, result.Device); err != nil {
		return result, err
	}
	app := filepath.Join(products, t.Name+".app")
	for _, file := range []string{t.Name, "game.dat", "Frameworks/MoltenVK.framework/MoltenVK"} {
		if _, err = os.Stat(filepath.Join(app, file)); err != nil {
			return result, fmt.Errorf("incomplete iOS app: %w", err)
		}
	}
	result.Executable, result.Archive = app, filepath.Join(app, "game.dat")
	slog.Info("Built iOS app", "path", app, "team", t.Team)
	return result, nil
}

func (p *Project) compileIOS(dir string, env, tags []string, revision string) error {
	overlay, err := p.iosOverlay(dir)
	if err != nil {
		return err
	}
	args := []string{"build", "-buildmode=c-archive", "-tags=" + strings.Join(gobuild.WithPrecision(tags), ","), "-o", filepath.Join(dir, "Kaiju.a")}
	if overlay != "" {
		args = append(args, "-overlay="+overlay)
	}
	var ldflags []string
	if !slices.Contains(tags, "debug") {
		ldflags = append(ldflags, "-s", "-w")
	}
	if p.Settings.CrashReporting.Destination != "" {
		ldflags = append(ldflags, "-X", "kaijuengine.com/engine/systems/crashreport.Revision="+revision)
	}
	if len(ldflags) > 0 {
		args = append(args, "-ldflags="+strings.Join(ldflags, " "))
	}
	cmd := exec.Command("go", append(args, "./src")...)
	// Preserve the workspace spelling through macOS symlinks (/var vs
	// /private/var). Go resolves the overlay and go.work relative to PWD.
	cmd.Dir, err = filepath.Abs(p.fileSystem.Name())
	if err != nil {
		return err
	}
	cmd.Env = append(p.buildEnvironment(env), "PWD="+cmd.Dir)
	if err = iosCommand(cmd); err != nil {
		return fmt.Errorf("compile iOS game: %w", err)
	}
	return nil
}
