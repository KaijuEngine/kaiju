//go:build editor && !rawsrc && !kaiju_packed

package main

import (
	"embed"

	"kaijuengine.com/editor/project/project_file_system"
)

// Ordinary go builds track the actual inputs. Never embed * at the module
// root, where old src.zip files, executables and local caches can accumulate.
//
//go:embed *.go go.mod go.sum automation bootstrap box3d build debug editor engine engine_entity_data
//go:embed file_templates framework generators integration_testing internal klib localization lua
//go:embed materials matrix network platform plugins recastnavigation registry rendering soloud tinybvh tools vfx
var sources embed.FS

func editorSources() project_file_system.EngineFileSystemInterface { return sources }
