package shader_designer

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"kaijuengine.com/editor/editor_events"
	"kaijuengine.com/editor/editor_workspace/shader_output"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/rendering"
)

type shaderTestEditor struct {
	ShaderDesignerEditorInterface
	pfs    *project_file_system.FileSystem
	cache  *content_database.Cache
	events editor_events.EditorEvents
}

func (e *shaderTestEditor) ProjectFileSystem() *project_file_system.FileSystem { return e.pfs }
func (e *shaderTestEditor) Cache() *content_database.Cache                     { return e.cache }
func (e *shaderTestEditor) Events() *editor_events.EditorEvents                { return &e.events }

func newShaderTestEditor(t *testing.T) *shaderTestEditor {
	t.Helper()
	root, err := project_file_system.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	cache := content_database.New()
	return &shaderTestEditor{pfs: &root, cache: &cache}
}

func TestShaderBundleRollback(t *testing.T) {
	ed := newShaderTestEditor(t)
	saved := 0
	ed.events.OnContentChangesSaved.Add(func(string) { saved++ })
	spv, err := content_database.SaveDocument("Original", "", []byte("before"), content_database.Spv{}, ed.pfs, ed.cache)
	if err != nil {
		t.Fatal(err)
	}
	if err := ed.pfs.WriteFile("graph.vert", []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	var added string
	injected := errors.New("late publication error")
	err = shader_output.Publish(ed, func(b *shader_output.Bundle) error {
		if err := b.Source("graph.vert", []byte("replacement")); err != nil {
			return err
		}
		if err := b.Source("graph.frag", []byte("new")); err != nil {
			return err
		}
		if _, err := b.Asset(spv.Id(), "Renamed", []byte("after"), content_database.Spv{}); err != nil {
			return err
		}
		var err error
		added, err = b.Asset("", "New", []byte("new"), content_database.Spv{})
		if err != nil {
			return err
		}
		return injected
	})
	if !errors.Is(err, injected) || saved != 0 || ed.cache.SourcePath(added) != "" || ed.pfs.FileExists("graph.frag") || ed.cache.SourcePath(spv.Id()) != spv.Path {
		t.Fatalf("incomplete rollback, saved %d, %v", saved, err)
	}
	for path, want := range map[string]string{"graph.vert": "old", spv.Path: "before"} {
		if got, err := ed.pfs.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("%s: got %q, %v", path, got, err)
		}
	}
}

func TestShaderDesignerComputeRebuild(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("glslc is not available")
	}
	ed := newShaderTestEditor(t)
	win := ShaderDesigner{host: &engine.Host{}, ed: ed}
	win.shader.ShaderData = rendering.ShaderData{Name: "Example", Compute: "test.comp", ComputeFlags: "-DX=2 -DY=3", EnableDebug: true}
	write := func(name, source string) {
		t.Helper()
		if err := ed.pfs.WriteFile(name, []byte(source), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("test.comp", `#version 450
#include "config.glsl"
layout(local_size_x=X,local_size_y=Y,local_size_z=Z) in;
void main(){}
`)
	write("config.glsl", "#define Z 4\n")
	if err := win.buildShader(); err != nil {
		t.Fatal(err)
	}
	id, spv := win.shader.id, win.shader.ComputeSpv
	var watch shaderWatch
	watch.refresh(win.shader.ShaderData, ed.pfs.FullPath)
	if watch.changed() {
		t.Fatal("unchanged shader prompted a rebuild")
	}
	write("config.glsl", "#define Z 5\n")
	later := time.Now().Add(time.Second)
	if err := os.Chtimes(ed.pfs.FullPath("config.glsl"), later, later); err != nil {
		t.Fatal(err)
	}
	if !watch.changed() {
		t.Fatal("compute include modification went unnoticed")
	}
	if err := win.buildShader(); err != nil {
		t.Fatal(err)
	}
	read := func(id string) []byte {
		t.Helper()
		buf, err := ed.pfs.ReadFile(ed.cache.SourcePath(id))
		if err != nil {
			t.Fatal(err)
		}
		return buf
	}
	src, code := read(id), read(spv)
	var shader rendering.ShaderData
	if err := json.Unmarshal(src, &shader); err != nil {
		t.Fatal(err)
	}
	compiled := shader.Compile()
	if id != win.shader.id || spv != shader.ComputeSpv || compiled.WorkGroups() != [3]uint32{2, 3, 5} || compiled.SelectLayout("Compute").SHA256 != fmt.Sprintf("%x", sha256.Sum256(code)) {
		t.Fatalf("expected recompiled shader with original IDs, got %+v", shader)
	}
	write("test.comp", "#error invalid\n")
	if err := win.buildShader(); err == nil || !bytes.Equal(src, read(id)) || !bytes.Equal(code, read(spv)) {
		t.Fatal("bad compute shader replaced last working shader")
	}
}
