package authoring

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/materials"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/materialbuild"
)

// CookStudio publishes the editable source and its runtime programs together.
func CookStudio(ctx context.Context, state ms.State, id string) ([]byte, error) {
	if err := ms.ValidateMetadata(state); err != nil {
		return nil, err
	}
	if state.Doc.Domain == materials.DomainCamera {
		camera, err := materialbuild.BuildCameraEffect(ctx, state.Doc)
		if err != nil {
			return nil, err
		}
		return json.Marshal(struct {
			Camera *lighting.CameraProgram
			Studio ms.State
		}{camera, state})
	}
	data, err := BuildStudio(ctx, state.Doc, StudioOptions(state, id))
	if err != nil {
		return nil, err
	}
	data.Program.Surface.Shader.Responses = state.Responses
	if err := data.ValidateProgram(); err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		rendering.MaterialData
		Studio ms.State
	}{data, state})
}

// StudioPreview separates the full-screen program from the reference surface
// so live previews, replay and thumbnails all shade the same scene.
func StudioPreview(ctx context.Context, s ms.State) (ms.State, *lighting.CameraProgram, error) {
	if s.Doc.Domain != materials.DomainCamera {
		return s, nil, nil
	}
	program, err := materialbuild.BuildCameraEffect(ctx, s.Doc)
	if err != nil {
		return s, nil, err
	}
	ref, err := ms.FromPreset("metal")
	return ref, program, err
}

// StudioOptions keeps previews and published programs on the same mesh ABI.
func StudioOptions(s ms.State, id string) materialbuild.Options {
	return materialbuild.Options{ID: id, PBR: s.PBR, Blend: s.Blend, TwoSided: s.TwoSided, Skinned: s.Skinned, CastShadows: s.Shadows, AlphaCutoff: s.Cutoff, Picking: true, UniformMaps: rendering.CookUniformMaps}
}

// BuildStudio builds previews and published assets with the matching SDK headers.
// A packaged editor has no on-disk shader checkout. Each job owns its temporary
// include directory so cancelling a preview cannot disturb a concurrent save.
func BuildStudio(ctx context.Context, doc materials.Document, opt materialbuild.Options) (rendering.MaterialData, error) {
	if opt.IncludeDir != "" {
		return materialbuild.Build(ctx, doc, opt)
	}
	const root = "editor/editor_embedded_content/editor_content/renderer/src"
	var empty rendering.MaterialData
	fs := project_file_system.EngineFS
	if fs.EngineFileSystemInterface == nil {
		return empty, fmt.Errorf("renderer SDK is unavailable")
	}
	entries, err := fs.ReadDir(root)
	if err != nil {
		return empty, err
	}
	dir, err := os.MkdirTemp("", "kaiju-material-")
	if err != nil {
		return empty, err
	}
	defer os.RemoveAll(dir)
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return empty, err
		}
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".glsl" {
			continue
		}
		data, err := fs.ReadFile(root + "/" + entry.Name())
		if err != nil {
			return empty, err
		}
		if err := os.WriteFile(filepath.Join(dir, entry.Name()), data, 0600); err != nil {
			return empty, err
		}
	}
	opt.IncludeDir = dir
	return materialbuild.Build(ctx, doc, opt)
}
