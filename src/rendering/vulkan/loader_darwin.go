package vulkan

import (
	"os"
	"path/filepath"
	"runtime"

	"kaijuengine.com/platform/dynlib"
)

func openLoader() (dynlib.Library, error) {
	if runtime.GOOS == "ios" {
		return dynlib.Open("@rpath/MoltenVK.framework/MoltenVK", "@executable_path/Frameworks/MoltenVK.framework/MoltenVK")
	}
	var names []string
	add := func(lib string) {
		names = append(names, lib)
		if sdk := os.Getenv("VULKAN_SDK"); filepath.IsAbs(sdk) {
			names = append(names, filepath.Join(sdk, "lib", lib))
		}
	}
	if os.Getenv("KAIJU_VULKAN_USE_LOADER") != "" {
		add("libvulkan.dylib")
		add("libvulkan.1.dylib")
	}
	add("libMoltenVK.dylib")
	return dynlib.Open(append(names, "@executable_path/../Frameworks/libMoltenVK.dylib", "@rpath/libMoltenVK.dylib", "/usr/local/lib/libMoltenVK.dylib", "/opt/homebrew/lib/libMoltenVK.dylib")...)
}
