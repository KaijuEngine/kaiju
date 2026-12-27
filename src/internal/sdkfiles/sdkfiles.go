// Package sdkfiles keeps the editor's SDK export and source archive generator
// in agreement about which bytes identify a runtime.
package sdkfiles

import (
	"fmt"
	"hash"
	"path"
	"strings"
)

// RuntimePinPrefix identifies the runtime SDK version in the ZIP comment.
const RuntimePinPrefix = "kaiju-runtime-sha256-v1:"

func SkipProjectFile(name string) bool {
	switch name {
	case "main.ed.go", "main.ed.dbg.go", "main.ed.dbg_test.go", "main.ed.sources.go", "main.ed.packed.go",
		"main.ed_test.go", "main.test.go", "build/generator.go", "src.zip", "kaiju-build.zip":
		return true
	}
	return false
}

// SkipSource applies to slash-separated paths during export only. Installed
// SDK verification must include every file, even an unexpected binary.
func SkipSource(name string, includeEditor bool) bool {
	if !includeEditor && (name == "editor" || strings.HasPrefix(name, "editor/")) {
		return true
	}
	switch name {
	case "build/title.go", "editor_plugin_registry.go", "go.work", "go.work.sum", "kaijuengine.com":
		return true
	}
	base := path.Base(name)
	// Delve can append a numeric suffix to a running executable.
	binary := strings.TrimRight(base, "0123456789")
	return strings.HasPrefix(base, ".") || SkipProjectFile(name) ||
		strings.EqualFold(binary, "__debug_bin") || strings.EqualFold(path.Ext(binary), ".exe")
}

// WriteHeader frames each path and its following file contents in walk order.
func WriteHeader(h hash.Hash, name string, size int64) {
	fmt.Fprintf(h, "%d:%s%d:", len(name), name, size)
}
