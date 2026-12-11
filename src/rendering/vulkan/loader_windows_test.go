package vulkan

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/platform/dynlib"
)

func TestWindowsLoader(t *testing.T) {
	t.Setenv("KAIJU_VULKAN_LOADER", "relative.dll")
	t.Setenv("VULKAN_SDK", t.TempDir())
	lib, err := openWindowsLoader(func(name string) (dynlib.Library, error) {
		if name != "vulkan-1.dll" {
			t.Fatalf("unexpected system DLL %q", name)
		}
		return 1, nil
	})
	if lib != 1 || err != nil {
		t.Fatalf("system loader should take precedence, got %v, %v", lib, err)
	}

	missing := errors.New("no system runtime")
	noSystem := func(string) (dynlib.Library, error) { return 0, missing }
	if _, err := openWindowsLoader(noSystem); !errors.Is(err, missing) || !strings.Contains(err.Error(), "absolute") {
		t.Fatalf("expected relative path rejection, got %v", err)
	}
	t.Setenv("KAIJU_VULKAN_LOADER", "")
	want := filepath.Join(os.Getenv("VULKAN_SDK"), "Bin", "vulkan-1.dll")
	if _, err := openWindowsLoader(noSystem); !errors.Is(err, missing) || !strings.Contains(err.Error(), want) {
		t.Fatalf("expected SDK loader attempt at %s, got %v", want, err)
	}
}

// Exercise the configured DLL even on runners that have a system runtime.
func TestConfiguredWindowsLoader(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") == "" || os.Getenv("KAIJU_VULKAN_LOADER") == "" {
		t.Skip("requires a configured Vulkan loader and driver tests")
	}
	lib, err := openWindowsLoader(func(string) (dynlib.Library, error) {
		return 0, errors.New("simulated missing system loader")
	})
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	if _, err := lib.Lookup("vkGetInstanceProcAddr"); err != nil {
		t.Fatal(err)
	}
}
