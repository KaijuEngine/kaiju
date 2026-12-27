package authoring

import (
	"context"
	"encoding/json"

	"kaijuengine.com/editor/authoring/materialcook"
	ms "kaijuengine.com/editor/authoring/materialstudio"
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
	return materialcook.Options(s, id)
}

// BuildStudio builds previews and published assets with the matching SDK headers.
func BuildStudio(ctx context.Context, doc materials.Document, opt materialbuild.Options) (rendering.MaterialData, error) {
	return materialcook.Build(ctx, doc, opt)
}
