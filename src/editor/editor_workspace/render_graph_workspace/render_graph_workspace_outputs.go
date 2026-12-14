/******************************************************************************/
/* render_graph_workspace_outputs.go                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package render_graph_workspace

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"kaijuengine.com/editor/editor_workspace/shader_output"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/shaderbuild"
)

const (
	renderGraphGeneratedSourcePrefix         = "render_graph_"
	renderGraphGeneratedVertexSourceSuffix   = ".vert"
	renderGraphGeneratedFragmentSourceSuffix = ".frag"
)

func (w *RenderGraphWorkspace) generateRenderGraphOutputs() error {
	defer tracing.NewRegion("RenderGraphWorkspace.generateRenderGraphOutputs").End()
	if w.ed == nil || w.Host == nil {
		return fmt.Errorf("render graph workspace is not initialized")
	}
	w.graph.flushPendingFieldValueEdits()
	if strings.TrimSpace(w.currentGraphID) == "" {
		return fmt.Errorf("render graph must be saved before generating outputs")
	}
	pfs := w.ed.ProjectFileSystem()
	if pfs == nil || w.ed.Cache() == nil {
		return fmt.Errorf("project file system or content cache is unavailable")
	}
	document := w.GraphDocument()
	compiled, err := compileRenderGraphDocumentOutput(document)
	if err != nil {
		return err
	}
	return w.buildRenderGraphOutputs(document, compiled)
}

func (w *RenderGraphWorkspace) buildRenderGraphOutputs(document RenderGraphDocument, compiled renderGraphCompiledOutput) error {
	pfs := w.ed.ProjectFileSystem()
	if err := ensureRenderGraphShaderInclude(pfs); err != nil {
		return err
	}
	generated := w.generated
	if strings.TrimSpace(generated.VertexSourcePath) == "" {
		generated.VertexSourcePath = renderGraphGeneratedVertexSourcePath(w.currentGraphID)
	}
	if strings.TrimSpace(generated.FragmentSourcePath) == "" {
		generated.FragmentSourcePath = renderGraphGeneratedFragmentSourcePath(w.currentGraphID)
	}
	if filepath.Ext(generated.VertexSourcePath) != ".vert" || filepath.Ext(generated.FragmentSourcePath) != ".frag" {
		return fmt.Errorf("invalid render graph shader output paths")
	}
	vertex, err := stageRenderGraphSource(pfs, generated.VertexSourcePath, compiled.VertexSource)
	if err != nil {
		return err
	}
	defer vertex.cleanup(pfs)
	fragment, err := stageRenderGraphSource(pfs, generated.FragmentSourcePath, compiled.FragmentSource)
	if err != nil {
		return err
	}
	defer fragment.cleanup(pfs)

	data := renderGraphShaderData(w.currentGraphID, generated, compiled.SamplerLabels)
	staged := map[string]string{data.Vertex: vertex.sourcePath, data.Fragment: fragment.sourcePath}
	data, binaries, err := shaderbuild.Build(data, func(path string) string {
		return pfs.FullPath(staged[path])
	})
	if err != nil {
		return err
	}
	if err = shader_output.ValidateReload(w.Host.ShaderCache(), data); err != nil {
		return err
	}
	err = shader_output.Publish(w.ed, func(b *shader_output.Bundle) error {
		if err := b.Source(data.Vertex, []byte(compiled.VertexSource)); err != nil {
			return err
		}
		if err := b.Source(data.Fragment, []byte(compiled.FragmentSource)); err != nil {
			return err
		}
		id, err := b.Shader(generated.ShaderID, w.currentName, &data, binaries)
		if err != nil {
			return err
		}
		generated.ShaderID = id
		generated.VertexSpvID = data.VertexSpv
		generated.FragmentSpvID = data.FragmentSpv
		material := renderGraphGeneratedMaterialData(id, compiled.Textures)
		raw, err := json.Marshal(material)
		if err != nil {
			return err
		}
		generated.MaterialID, err = b.Asset(generated.MaterialID, w.currentName+" Material", raw, content_database.Material{})
		if err != nil {
			return err
		}
		document.Generated = &generated
		raw, err = SerializeRenderGraphDocument(document)
		if err != nil {
			return err
		}
		if _, err = b.Asset(w.currentGraphID, "", raw, content_database.RenderGraph{}); err != nil {
			return err
		}
		materials := w.Host.MaterialCache()
		if _, found := materials.FindMaterial(generated.MaterialID); found {
			return materials.ReplaceMaterial(generated.MaterialID)
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.generated = generated
	w.Host.ShaderCache().ReloadShader(data.Compile())
	return nil
}

type stagedRenderGraphFragment struct {
	sourcePath string
}

func stageRenderGraphSource(pfs *project_file_system.FileSystem, finalPath, source string) (stagedRenderGraphFragment, error) {
	if err := content_database.ValidateSourcePath(pfs, filepath.ToSlash(finalPath)); err != nil {
		return stagedRenderGraphFragment{}, err
	}
	dir := filepath.ToSlash(filepath.Dir(finalPath))
	tempPath := filepath.ToSlash(filepath.Join(dir, "."+rand.Text()+filepath.Ext(finalPath)))
	if err := pfs.MkdirAll(dir, os.ModePerm); err != nil {
		return stagedRenderGraphFragment{}, err
	}
	if err := pfs.WriteFile(tempPath, []byte(source), os.ModePerm); err != nil {
		return stagedRenderGraphFragment{}, err
	}
	return stagedRenderGraphFragment{sourcePath: tempPath}, nil
}

func (s stagedRenderGraphFragment) cleanup(pfs *project_file_system.FileSystem) {
	if strings.TrimSpace(s.sourcePath) == "" {
		return
	}
	if err := pfs.Remove(s.sourcePath); err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Warn("failed to remove staged render graph fragment", "path", s.sourcePath, "error", err)
	}
}

var renderGraphShaderIncludes = [...]string{
	"shadow_filter.glsl", "reflection_uniforms.glsl", "atmosphere_uniforms.glsl", "kaiju.glsl",
}

func ensureRenderGraphShaderInclude(pfs *project_file_system.FileSystem) error {
	for _, name := range renderGraphShaderIncludes {
		includePath := filepath.ToSlash(filepath.Join(project_file_system.SrcShaderFolder, name))
		if pfs.FileExists(includePath) {
			continue
		}
		data, err := project_file_system.EngineFS.ReadFile(
			"editor/editor_embedded_content/editor_content/renderer/src/" + name)
		if err != nil {
			return err
		}
		if err = pfs.MkdirAll(project_file_system.SrcShaderFolder, os.ModePerm); err != nil {
			return err
		}
		if err = pfs.WriteFile(includePath, data, os.ModePerm); err != nil {
			return err
		}
	}
	return nil
}

func renderGraphShaderData(graphID string, generated RenderGraphGenerated, samplerLabels []string) rendering.ShaderData {
	if len(samplerLabels) == 0 {
		samplerLabels = renderGraphSamplerLabels(renderGraphDefaultTextureSlots())
	}
	return rendering.ShaderData{
		Name:             renderGraphGeneratedShaderName(graphID),
		DrawInstanceData: "pbr",
		Vertex:           filepath.ToSlash(generated.VertexSourcePath),
		Fragment:         filepath.ToSlash(generated.FragmentSourcePath),
		SamplerLabels:    append([]string(nil), samplerLabels...),
		VertexSpv:        generated.VertexSpvID,
		FragmentSpv:      generated.FragmentSpvID,
	}
}

func renderGraphGeneratedMaterialData(shaderID string, textures []rendering.MaterialTextureData) rendering.MaterialData {
	if len(textures) == 0 {
		textures = renderGraphDefaultTextureSlots()
	}
	return rendering.MaterialData{
		Shader:          shaderID,
		RenderPass:      "opaque.renderpass",
		ShaderPipeline:  "basic.shaderpipeline",
		Textures:        append([]rendering.MaterialTextureData(nil), textures...),
		IsLit:           true,
		ReceivesShadows: true,
		CastsShadows:    true,
	}
}

func renderGraphGeneratedFragmentSourcePath(graphID string) string {
	return filepath.ToSlash(filepath.Join(project_file_system.SrcShaderFolder,
		renderGraphGeneratedSourcePrefix+renderGraphGeneratedAssetKey(graphID)+renderGraphGeneratedFragmentSourceSuffix))
}

func renderGraphGeneratedVertexSourcePath(graphID string) string {
	return filepath.ToSlash(filepath.Join(project_file_system.SrcShaderFolder,
		renderGraphGeneratedSourcePrefix+renderGraphGeneratedAssetKey(graphID)+renderGraphGeneratedVertexSourceSuffix))
}

func renderGraphGeneratedShaderName(graphID string) string {
	return renderGraphGeneratedSourcePrefix + renderGraphGeneratedAssetKey(graphID)
}

func renderGraphGeneratedAssetKey(graphID string) string {
	key := strings.TrimSpace(graphID)
	key = strings.TrimSuffix(key, ".rendergraph")
	key = strings.TrimSuffix(key, filepath.Ext(key))
	key = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return '_'
	}, key)
	key = strings.Trim(key, "_")
	if key == "" {
		return "unsaved"
	}
	return key
}
