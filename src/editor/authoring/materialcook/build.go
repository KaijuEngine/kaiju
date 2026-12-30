// Package materialcook builds Studio programs with the editor's renderer SDK.
// The authoring tools and the derived products for older projects share it.
package materialcook

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/materials"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/materialbuild"
)

// Options keeps previews and published programs on the same mesh ABI.
func Options(s ms.State, id string) materialbuild.Options {
	// Match the native opaque PBR shadow filter on surfaces whose alpha is
	// always one. A graph can still carry alpha through either opacity or
	// a combined surface. Keep its existing pipeline and blend behaviour.
	receiver := s.PBR && s.Blend == "opaque" && s.Doc.Domain == materials.DomainSurface &&
		s.Doc.Outputs["color"] != "" && s.Doc.Outputs["opacity"] == "" && s.Doc.Outputs["surface"] == ""
	return materialbuild.Options{
		ID: id, PBR: s.PBR, Blend: s.Blend, TwoSided: s.TwoSided, Skinned: s.Skinned,
		CastShadows: s.Shadows, AlphaCutoff: s.Cutoff, Picking: true, ReceiverPlane: receiver,
	}
}

var rendererStages materialbuild.StageCache

// Build builds previews and published assets with the matching SDK headers.
// A packaged editor has no on-disk shader checkout. Each job owns its temporary
// include directory so cancelling a preview cannot disturb a concurrent save.
func Build(ctx context.Context, doc materials.Document, opt materialbuild.Options) (rendering.MaterialData, error) {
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
	headers := sha256.New()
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
		fmt.Fprintf(headers, "%s\x00%d\x00", entry.Name(), len(data))
		headers.Write(data)
		if err := os.WriteFile(filepath.Join(dir, entry.Name()), data, 0600); err != nil {
			return empty, err
		}
	}
	opt.IncludeDir = dir
	opt.StageCache = &rendererStages
	copy(opt.IncludeDigest[:], headers.Sum(nil))
	return materialbuild.Build(ctx, doc, opt)
}
