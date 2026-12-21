// Copyright (c) 2015-present Brent Farris. MIT License.

package project

import (
	"runtime"
	"testing"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/rendering"
)

func TestProjectRenderer(t *testing.T) {
	t.Setenv("KAIJU_RENDERER", "")
	t.Setenv("KAIJU_BUILD_D3D12", "")
	fs, err := pfs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	if err := fs.Mkdir(pfs.DatabaseFolder, 0755); err != nil {
		t.Fatal(err)
	}
	windows := runtime.GOOS == "windows" && runtime.GOARCH == "amd64"
	var p Project
	for _, tc := range []struct {
		json, renderer string
		dxil           bool
	}{
		{`{}`, rendering.BackendVulkan, false},
		{`{"Renderer":"d3d12"}`, rendering.BackendD3D12, windows},
		{`{"Name":"Older game"}`, rendering.BackendVulkan, false},
		{`{"Renderer":"vulkan"}`, rendering.BackendVulkan, false},
	} {
		if err := fs.WriteFile(pfs.ProjectConfigFile, []byte(tc.json), 0644); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if err := p.Settings.load(&fs); err != nil {
				t.Fatal(err)
			}
			if p.Settings.Renderer != tc.renderer || p.buildDXIL() != tc.dxil {
				t.Fatalf("%s selected %q, DXIL %t", tc.json, p.Settings.Renderer, p.buildDXIL())
			}
		}
	}
	t.Setenv("KAIJU_BUILD_D3D12", "1")
	if p.buildDXIL() != windows || p.Settings.useD3D12() {
		t.Fatal("build override should only request DXIL on Windows x64")
	}
}
