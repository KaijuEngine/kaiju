// Copyright (c) 2015-present Brent Farris. MIT License.

package material_workspace

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/materials"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/materialbuild"
)

// Build both previews and published assets with the matching SDK headers.
// A packaged editor has no on-disk shader checkout. Each job owns its temporary
// include directory so cancelling a preview cannot disturb a concurrent save.
func buildStudio(ctx context.Context, doc materials.Document, opt materialbuild.Options) (rendering.MaterialData, error) {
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

type previewResult struct {
	key   [32]byte
	slot  int
	attrs []materials.RendererAttribute
	data  rendering.MaterialData
	err   error
}

// The cache identity tracks the renderer ABI, not slider values or graph
// structure. Compatible shader edits reuse a pipeline via ReloadProgram.
// Two independent slots keep a pinned comparison immune to active reloads.
func previewPlan(doc materials.Document, opt materialbuild.Options, slot int) (previewResult, materialbuild.Options) {
	r := previewResult{slot: slot}
	program, err := materials.Compile(doc)
	if err != nil {
		r.err = err
		return r, opt
	}
	layout, err := program.RendererLayout()
	if err != nil {
		r.err = err
		return r, opt
	}
	r.attrs = layout.Attributes
	layout.Attributes = slices.Clone(layout.Attributes)
	for i := range layout.Attributes {
		layout.Attributes[i].Default = nil
	}
	opt.ID = ""
	// Preview the mesh at rest. Stage-specific permutations are built on save.
	opt.Picking, opt.CastShadows, opt.Skinned = false, false, false
	if opt.Blend == "" {
		opt.Blend = "opaque"
	}
	abi, err := json.Marshal([]any{program.Domain, layout, opt.Textures, opt.Filters})
	if err != nil {
		r.err = err
		return r, opt
	}
	key, err := json.Marshal([]any{program.Modules, abi, opt})
	if err != nil {
		r.err = err
		return r, opt
	}
	r.key = sha256.Sum256(key)
	hash := sha256.Sum256(abi)
	opt.ID = fmt.Sprintf("studio/%x/%d", hash[:16], slot)
	return r, opt
}

func (p *studioPreview) stopBuild() {
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	p.pending = nil
}

func (p *studioPreview) request(doc materials.Document, opt materialbuild.Options) {
	if p.pending == nil {
		p.pendingSince = time.Now()
	}
	p.stopBuild()
	// Take a deep snapshot before the worker starts. Its only communication
	// with the host is this job's buffered reply, detached on cancellation.
	source, err := json.Marshal(doc)
	if err != nil {
		p.status = err.Error()
		return
	}
	opt.Textures = maps.Clone(opt.Textures)
	opt.Filters = maps.Clone(opt.Filters)
	var active [32]byte
	slot := 0
	if p.live != nil {
		active = p.live.key
		slot = p.live.slot
	}
	if p.pinned != nil {
		slot = 1 - p.pinned.slot
	}
	ctx, cancel := context.WithCancel(context.Background())
	reply := make(chan previewResult, 1)
	p.cancel, p.pending = cancel, reply
	if p.live == nil {
		p.status = "Building preview"
	}
	go func() {
		doc, err := materials.Decode(source)
		if err != nil {
			reply <- previewResult{err: err}
			return
		}
		r, opt := previewPlan(doc, opt, slot)
		if r.err == nil && r.key != active {
			// Debounce structural edits. Numeric overrides never wait for
			// glslc, including when their values change on consecutive frames.
			select {
			case <-ctx.Done():
				return
			case <-time.After(90 * time.Millisecond):
			}
			r.data, r.err = buildStudio(ctx, doc, opt)
		}
		reply <- r
	}()
}

func (p *studioPreview) poll() {
	select {
	case result := <-p.pending:
		p.stopBuild()
		if err := p.apply(result); err != nil {
			p.status = err.Error()
			if p.live != nil {
				p.status = "Last valid preview · " + p.status
			}
		} else {
			p.status = "Live"
		}
	default:
		if p.pending != nil && time.Since(p.pendingSince) > 90*time.Millisecond {
			p.status = "Building preview"
		}
	}
}

func (p *studioPreview) apply(r previewResult) error {
	if r.err != nil {
		return r.err
	}
	if p.live != nil && p.live.key == r.key {
		return p.live.parameters(r.attrs)
	}
	if r.data.Program == nil {
		return fmt.Errorf("preview has no material program")
	}
	host := p.ed.Host()
	cache := host.MaterialCache()
	name := r.data.Program.Surface.Shader.Name
	mat, installed := cache.FindMaterial(name)
	var err error
	if installed {
		err = mat.ReloadProgram(host.ShaderCache(), r.data)
	} else {
		mat, err = cache.InstallProgram(r.data)
	}
	if err != nil {
		return err
	}
	next := &previewSample{key: r.key, mat: mat, attrs: r.attrs, slot: r.slot}
	if err := p.draw(next); err != nil {
		return err
	}
	p.live.destroy()
	p.live = next
	p.position()
	return nil
}
