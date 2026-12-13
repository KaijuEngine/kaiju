package project

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	pfs "kaijuengine.com/editor/project/project_file_system"
)

func buildTestProject(t *testing.T) *Project {
	t.Helper()
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	t.Setenv("GOOS", runtime.GOOS)
	t.Setenv("GOARCH", runtime.GOARCH)
	p := new(Project)
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	p.fileSystem.Root = root
	for _, dir := range []string{"src", "kaiju/build", "build", "build/android"} {
		if err := root.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{
		"go.mod":             "module example.org/testgame\n\ngo 1.26.0\n",
		"src/main.go":        "package main\nfunc main() {}\n",
		"build/zz-unrelated": "do not launch",
	} {
		if err := root.WriteFile(name, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func TestBuildDesktopLaunchesOnlyTheSuccessfulBuild(t *testing.T) {
	p := buildTestProject(t)
	want := p.fileSystem.FullPath(filepath.Join("build", "game"))
	if runtime.GOOS == "windows" {
		want += ".exe"
	}
	startErr := errors.New("test launch failure")
	starts := 0
	start := func(path string) error {
		starts++
		if path != want {
			t.Fatalf("start path = %q, want %q", path, want)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
		if !p.fileSystem.Exists(pfs.DebugFolder + "/paths.json") {
			t.Fatal("start before packaging completed")
		}
		return startErr
	}
	if err := p.BuildDesktop(nil, start, "debug"); !errors.Is(err, startErr) || starts != 1 {
		t.Fatalf("start error = %v, launch count = %d", err, starts)
	}

	// Leave the last executable in place while a subsequent build fails.
	t.Setenv("GOFLAGS", "-n")
	if err := p.BuildDesktop(nil, start, "debug"); err == nil || !strings.Contains(err.Error(), "publish game executable") || starts != 1 {
		t.Fatalf("dry run error = %v, launch count = %d", err, starts)
	}
	t.Setenv("GOFLAGS", "")
	if err := p.fileSystem.WriteFile("src/main.go", []byte("package main\nfunc main() { broken() }"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := p.BuildDesktop(nil, start, "debug"); err == nil || !strings.Contains(err.Error(), "broken") || starts != 1 {
		t.Fatalf("compile error = %v, launch count = %d", err, starts)
	}
}

func TestBuildDesktopSkipsLaunchOnGenerationOrPackagingErrors(t *testing.T) {
	for _, tc := range []struct{ name, blocked, want string }{
		{"title", pfs.ProjectCodeGameTitle, "write project title"},
		{"registry", pfs.EntityDataBindingInit, "write data binding registry"},
		{"debug index", pfs.DebugFolder + "/paths.json", "package game content"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := buildTestProject(t)
			if tc.name == "title" {
				// Block creation of the title's parent directory.
				if err := p.fileSystem.Remove(filepath.Dir(tc.blocked)); err != nil {
					t.Fatal(err)
				}
			} else if err := p.fileSystem.MkdirAll(tc.blocked, 0755); err != nil {
				t.Fatal(err)
			}
			err := p.BuildDesktop(nil, func(string) error {
				t.Fatal("launched game after failed build")
				return nil
			}, "debug")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}
