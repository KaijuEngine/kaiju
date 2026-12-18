//go:build editor && debug

package integration_testing

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/project"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

// TestScene2DRelease consumes completed TestScene2D projects. Use clean copies
// without .kaiju so that no package can depend on an earlier import cache.
// Only game.dat and the release executable travel to the launch directory.
func TestScene2DRelease(t *testing.T) {
	source, editor := os.Getenv("KAIJU_SCENE2D_RELEASE"), os.Getenv("KAIJU_SCENE2D_EDITOR")
	if source == "" {
		t.Skip("set KAIJU_SCENE2D_RELEASE to the TestScene2D evidence directory")
	}
	if !filepath.IsAbs(source) || !filepath.IsAbs(editor) {
		t.Fatal("use absolute paths for the evidence directory and editor")
	}
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	out, err := os.MkdirTemp(filepath.Join(repo, ".cache"), "release2d-")
	if err != nil {
		t.Fatal(err)
	}
	t.Log("Evidence:", out)
	for _, scene := range []string{"Story", "Pixel", "Mixed", "Dialogue", "Hotspots", "Platformer", "RPG", "Cards", "Isometric"} {
		t.Run(scene, func(t *testing.T) {
			original := filepath.Join(source, scene)
			root := filepath.Join(out, scene)
			f := releaseFixture{t}
			for _, dir := range []string{"src", "Content", "database"} {
				f.must(os.CopyFS(filepath.Join(root, dir), os.DirFS(filepath.Join(original, dir))))
			}
			for _, file := range []string{"go.work", "engine.json"} {
				f.must(os.WriteFile(filepath.Join(root, file), f.read(filepath.Join(original, file)), 0644))
			}
			validate := func() { t.Helper(); f.run(repo, editor, nil, "validate", "--project", root) }
			validate()
			if ndk := os.Getenv("KAIJU_SCENE2D_NDK"); ndk != "" {
				f.android(repo, root, ndk)
				validate()
				return
			}
			// Inject a frame capture after normal startup, in the test copy only.
			game := filepath.Join(root, "src/game.go")
			main := f.read(game)
			hook := []byte("gh.MainLoaded(host, loadResult)")
			if bytes.Count(main, hook) != 1 {
				t.Fatal("expected the generated game's MainLoaded call")
			}
			f.must(os.WriteFile(game, bytes.Replace(main, hook, append(hook, []byte("\n\tcaptureRelease(host, loadResult)")...), 1), 0644))
			f.must(os.WriteFile(filepath.Join(root, "src/release_capture.go"), f.read("testdata/scene2d/release/capture.go"), 0644))
			validate()
			f.run(repo, editor, nil, "build", "--release", "--project", root)
			reference := "check/start.png"
			switch scene {
			case "Story", "Pixel", "Mixed":
				reference = "baseline/framing.png"
			case "Isometric":
				reference = "check/marsh.png"
			}
			archive := f.read(filepath.Join(root, "build/game.dat"))
			if len(archive) == 0 {
				t.Fatal("empty game.dat")
			}
			targets := []string{runtime.GOOS + "/" + runtime.GOARCH}
			if cross := os.Getenv("KAIJU_SCENE2D_CROSS"); cross != "" {
				targets = append(targets, strings.Split(cross, ",")...)
			}
			for i, target := range targets {
				t.Run(target, func(t *testing.T) {
					f := releaseFixture{t}
					platform, arch, ok := strings.Cut(target, "/")
					if !ok || (platform != "linux" && platform != "windows" && platform != "darwin") || (arch != "amd64" && arch != "arm64") {
						t.Fatalf("invalid desktop target %q", target)
					}
					dir := filepath.Join(root, "packages", platform+"-"+arch)
					f.must(os.MkdirAll(dir, 0755))
					f.must(os.WriteFile(filepath.Join(dir, "game.dat"), archive, 0644))
					binary := "game"
					if platform == "windows" {
						binary += ".exe"
					}
					path := filepath.Join(dir, binary)
					if i == 0 {
						f.must(os.WriteFile(path, f.read(filepath.Join(root, "build", binary)), 0755))
						f.run(dir, path, nil)
					} else {
						f.run(root, "go", []string{"CGO_ENABLED=0", "GOOS=" + platform, "GOARCH=" + arch, "GOWORK=" + filepath.Join(root, "go.work")}, "build", "-ldflags=-s -w", "-o", path, "./src")
						if runtime.GOOS != "windows" || target != "linux/amd64" || os.Getenv("KAIJU_SCENE2D_WSL") == "" {
							t.Log("cross-compiled only, no runtime verification")
							return
						}
						f.run(dir, "wsl.exe", nil, "-d", os.Getenv("KAIJU_SCENE2D_WSL"), "--", "./game")
					}
					_, rms, _, err := automation.CompareStudioPNGs(f.read(filepath.Join(original, reference)), f.read(filepath.Join(dir, "release.png")))
					f.must(err)
					t.Logf("game.dat %d bytes, Play vs release RMS %.5f", len(archive), rms)
					if rms > .025 {
						t.Errorf("archive render diverged from %s", reference)
					}
				})
			}
		})
	}
}

type releaseFixture struct{ *testing.T }

// Build the same unmodified project as an unsigned Android release. Check
// both payloads even if Gradle reports success without rebuilding the APK.
func (t releaseFixture) android(repo, root, ndk string) {
	original := pfs.EngineFS
	defer func() { pfs.EngineFS = original }()
	pfs.EngineFS.EngineFileSystemInterface = os.DirFS(filepath.Join(repo, "src")).(pfs.EngineFileSystemInterface)
	var p project.Project
	t.must(p.Open(root))
	defer p.FileSystem().Close()
	p.Settings.Android.ApplicationId = "com.kaijuengine.fixture." + strings.ToLower(filepath.Base(root))
	t.must(p.BuildAndroid(&editor_embedded_content.EditorContent{Pfs: p.FileSystem()}, ndk, os.Getenv("JAVA_HOME"), nil))
	files, err := filepath.Glob(filepath.Join(root, pfs.ProjectBuildAndroidFolder, "app/build/outputs/apk/release/*.apk"))
	t.must(err)
	if len(files) != 1 {
		t.Fatalf("expected one APK, got %v", files)
	}
	apk, err := zip.OpenReader(files[0])
	t.must(err)
	defer apk.Close()
	for _, name := range []string{"assets/game.dat", "lib/arm64-v8a/libkaiju_android.so"} {
		entry, err := apk.Open(name)
		t.must(err)
		info, err := entry.Stat()
		entry.Close()
		t.must(err)
		if info.Size() == 0 {
			t.Fatalf("empty %s", name)
		}
		t.Logf("%s %d bytes", name, info.Size())
	}
	t.Log("APK only, no device verification", files[0])
}

func (t releaseFixture) must(err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func (t releaseFixture) read(name string) []byte {
	t.Helper()
	data, err := os.ReadFile(name)
	t.must(err)
	return data
}
func (t releaseFixture) run(dir, exe string, env []string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	log, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", exe, args, err, log)
	}
	if len(log) > 0 {
		t.Logf("%s", log)
	}
}
