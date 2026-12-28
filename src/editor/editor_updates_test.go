package editor

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/editor/internal/updater"
)

func TestNightlyModulePins(t *testing.T) {
	const path = "example.com/plugin"
	dep := &debug.Module{Path: path, Version: "v1.2.3"}
	info := &debug.BuildInfo{Deps: []*debug.Module{dep}}
	if moduleVersion(info, path) != "v1.2.3" {
		t.Fatal("lost installed module version")
	}
	for _, v := range []string{"", "latest", "master", "(devel)"} {
		dep.Version = v
		if moduleVersion(info, path) != "" {
			t.Fatal("accepted unresolved version", v)
		}
	}
	dep.Version = "v1.2.3"
	dep.Replace = &debug.Module{Path: "../local"}
	if moduleVersion(info, path) != "" {
		t.Fatal("accepted replaced version")
	}
}

func TestNightlySourceSnapshot(t *testing.T) {
	dir := t.TempDir()
	cfg := editor_plugin.PluginConfig{PackageName: "native", Enabled: true}
	path := writePluginFixture(t, dir, "native", cfg, "module example.com/native\n")
	plugins := []editor_plugin.PluginInfo{{Config: cfg, Path: path}, {Path: "git://example.com/other@latest", Config: cfg}, {Path: "disabled"}}
	before, err := localFingerprint(plugins)
	if err != nil || before == "" {
		t.Fatal(before, err)
	}
	if err = os.WriteFile(filepath.Join(path, "shader.glsl"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	after, err := localFingerprint(plugins)
	if err != nil || before == after {
		t.Fatal("embedded file change missed", err)
	}
}

func TestNightlyCancelledClose(t *testing.T) {
	dir := t.TempDir()
	i := updater.Install{Dir: dir}
	u := &editorUpdate{install: i, request: updater.Request{ID: "test"}}
	ed := Editor{pendingUpdate: u, closePending: true}
	path := i.Candidate("test")
	if err := os.WriteFile(path, []byte("candidate"), 0600); err != nil {
		t.Fatal(err)
	}
	ed.cancelClose()
	if _, err := os.Stat(path); !os.IsNotExist(err) || ed.pendingUpdate != nil || ed.closePending {
		t.Fatal("cancel left an armed installation")
	}
}

// Build a real local plugin using the source archive in the downloaded
// executable. Only the child uses the temporary editor profile.
func TestNightlyRebuild(t *testing.T) {
	exe := os.Getenv("KAIJU_TEST_NIGHTLY_EDITOR")
	if exe == "" {
		if os.Getenv("KAIJU_TEST_NIGHTLY") != "1" {
			t.Skip("requires packaged editor sources")
		}
		exe = filepath.Join(t.TempDir(), "nightly"+updater.ExeSuffix())
		pub, _, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		const prefix = " -X kaijuengine.com/editor/internal/updater."
		flags := "-s -w" + prefix + "Tag=26.12.26.2-nightly" + prefix + "Revision=test" + prefix + "PublicKeys=" + base64.StdEncoding.EncodeToString(pub)
		cmd := exec.CommandContext(t.Context(), "go", "build", "-tags=debug,editor", "-ldflags="+flags, "-o", exe, ".")
		cmd.Dir = ".."
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("build: %v %s", e, b)
		}
	}
	dir := t.TempDir()
	for _, name := range []string{"GOPATH", "GOCACHE", "GOMODCACHE"} {
		path, err := exec.CommandContext(t.Context(), "go", "env", name).Output()
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv(name, strings.TrimSpace(string(path)))
	}
	t.Setenv("APPDATA", filepath.Join(dir, "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(dir, "Local"))
	t.Setenv("KAIJU_SDK_ROOT", filepath.Join(dir, "sdk"))
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	folder, err := editor_plugin.PluginsFolder()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(folder, dir+string(filepath.Separator)) {
		t.Fatal("test profile escaped temporary directory")
	}
	cfg := editor_plugin.PluginConfig{PackageName: "native", Enabled: true}
	plugin := writePluginFixture(t, folder, "native", cfg, "module example.com/native\n\ngo 1.27.0\n")
	code := `package native
import ("kaijuengine.com/editor";"kaijuengine.com/editor/editor_plugin";"os")
type Plugin struct{}
func(Plugin) Launch(editor_plugin.EditorInterface)error{
	if path:=os.Getenv("KAIJU_TEST_REOPEN");path!=""{
		if err:=os.WriteFile(path,[]byte("opened"),0600);err!=nil{os.Exit(2)}
		os.Exit(0)
	}
	return nil
}
func init(){editor.RegisterPlugin("example.com/native",Plugin{})}
`
	file := filepath.Join(plugin, "plugin.go")
	if err = os.WriteFile(file, []byte(code), 0600); err != nil {
		t.Fatal(err)
	}
	ps, err := editor_plugin.EnabledForUpdate()
	if err != nil || len(ps) != 1 {
		t.Fatal(ps, err)
	}
	manifest := filepath.Join(plugin, "plugin.json")
	before, _ := os.ReadFile(manifest)
	s := pluginSnapshot{Plugins: ps, Modules: []string{"example.com/native"}}
	s.Sources, err = localFingerprint(ps)
	if err != nil {
		t.Fatal(err)
	}
	built, err := s.rebuild(t.Context(), exe, dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(built); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("KAIJU_TEST_NIGHTLY_EDITOR") == "" {
		testProjectReopen(t, dir, built, s.Modules)
	}
	if err = os.WriteFile(file, []byte("not valid Go"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.rebuild(t.Context(), exe, t.TempDir()); err == nil {
		t.Fatal("accepted changed source")
	}
	s.Sources, err = localFingerprint(ps)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.rebuild(t.Context(), exe, t.TempDir()); err == nil {
		t.Fatal("accepted invalid source")
	}
	after, _ := os.ReadFile(manifest)
	if string(before) != string(after) {
		t.Fatal("updater changed plugin settings")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = s.rebuild(ctx, exe, dir); err == nil {
		t.Fatal("cancelled build proceeded")
	}
	if err = os.WriteFile(manifest, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = editor_plugin.EnabledForUpdate(); err == nil {
		t.Fatal("ignored malformed configuration")
	}
	cfg.Enabled = false
	data, _ := json.Marshal(cfg)
	if err = os.WriteFile(manifest, data, 0600); err != nil {
		t.Fatal(err)
	}
	if ps, err = editor_plugin.EnabledForUpdate(); err != nil || len(ps) != 0 {
		t.Fatal("included disabled plugin", err)
	}
}

// Launch runs only after finishProjectLoad. The fixture exits there before
// the editor can start a background game build in the temporary project.
func testProjectReopen(t *testing.T, dir, exe string, modules []string) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	watchdog := time.AfterFunc(90*time.Second, cancel)
	defer watchdog.Stop()
	project := filepath.Join(dir, "Reopen test")
	create := exec.CommandContext(ctx, exe, "-newproject="+project)
	create.Dir = dir
	if out, err := create.CombinedOutput(); err != nil {
		t.Fatalf("create project: %v %s", err, out)
	}
	marker := filepath.Join(dir, "reopened")
	t.Setenv("KAIJU_TEST_REOPEN", marker)
	cmd := exec.CommandContext(ctx, exe, updater.TrialArg)
	cmd.Dir, cmd.Stderr = dir, os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	// A descendant may inherit stdout. Let Wait bound that pipe's lifetime
	// even if the editor exits before acknowledging the picker.
	out, write := io.Pipe()
	cmd.Stdout = write
	cmd.WaitDelay = time.Second
	r := updater.Request{ID: rand.Text(), Project: project, Plugins: modules,
		Old: updater.Build{Tag: "26.12.26.1-nightly", Digest: strings.Repeat("a", 64)},
		New: updater.Build{Tag: "26.12.26.2-nightly", Digest: strings.Repeat("b", 64)}}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		write.CloseWithError(cmd.Wait())
		close(done)
	}()
	defer func() {
		cancel()
		out.Close()
		<-done
	}()
	if err = json.NewEncoder(in).Encode(r); err != nil {
		t.Fatal(err)
	}
	log := bufio.NewReader(out)
	for {
		line, err := log.ReadString('\n')
		if err != nil {
			t.Fatal("no picker acknowledgment", err)
		}
		if strings.TrimRight(line, "\r\n") == r.ID {
			break
		}
	}
	if !watchdog.Stop() {
		t.Fatal("timed out waiting for picker acknowledgment")
	}
	if _, err = os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("opened project before commit")
	}
	// After commit the editor discovers components in a fresh project.
	// That can require a cold Go build, independent of picker startup.
	watchdog.Reset(3 * time.Minute)
	if _, err = in.Write([]byte("commit\n")); err != nil {
		t.Fatal(err)
	}
	in.Close()
	if _, err = io.Copy(os.Stderr, log); err != nil {
		if ctx.Err() != nil {
			t.Fatalf("timed out waiting for plugin launch after commit: %v", err)
		}
		t.Fatal("project launch", err)
	}
	if data, err := os.ReadFile(marker); err != nil || string(data) != "opened" {
		t.Fatal("plugin did not launch", err)
	}
}
