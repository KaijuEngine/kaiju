package vulkan

import (
	"fmt"
	"os"
	"path/filepath"

	"kaijuengine.com/platform/dynlib"
)

func openLoader() (dynlib.Library, error) {
	return openWindowsLoader(dynlib.OpenSystem)
}

func openWindowsLoader(openSystem func(string) (dynlib.Library, error)) (dynlib.Library, error) {
	const name = "vulkan-1.dll"
	lib, err := openSystem(name)
	if err == nil {
		return lib, nil
	}
	systemErr := fmt.Errorf("loading %s from System32: %w", name, err)

	// CI uses MSYS2's Vulkan loader on runners without a system runtime.
	path := os.Getenv("KAIJU_VULKAN_LOADER")
	if path == "" {
		sdk := os.Getenv("VULKAN_SDK")
		if sdk == "" {
			return 0, systemErr
		}
		path = filepath.Join(sdk, "Bin", name)
	}
	lib, err = dynlib.OpenAbsolute(path)
	if err != nil {
		return 0, fmt.Errorf("%w; loading %s: %w", systemErr, path, err)
	}
	return lib, nil
}
