// Copyright (c) 2015-present Brent Farris. MIT License.

package material_workspace

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/materials"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/materialbuild"
)

type previewResult struct {
	camera *lighting.CameraProgram
	masks  map[maskBinding]string
	writes []maskWrite
	key    [32]byte
	slot   int
	attrs  []materials.RendererAttribute
	data   rendering.MaterialData
	err    error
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
	// Picking is Stage-only. Pose and caster variants are shared with replay.
	opt.Picking = false
	if opt.Blend == "" {
		opt.Blend = "opaque"
	}
	abi, err := json.Marshal([]any{program.Domain, layout, opt.Textures, opt.Filters, opt.CastShadows, opt.VirtualTextures})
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

func (p *studioPreview) request(doc materials.Document, opt materialbuild.Options, updates ...ms.MaskUpdate) {
	p.stopBuild()
	var active [32]byte
	var masks map[maskBinding]string
	slot := 0
	if p.live != nil {
		active, masks, slot = p.live.key, p.live.masks, p.live.slot
	}
	if p.pinned != nil {
		slot = 1 - p.pinned.slot
	}
	pages := snapshotMasks(&doc, slot, masks, updates)
	// Take a deep snapshot before the worker starts. Its only communication
	// with the host is this job's buffered reply, detached on cancellation.
	source, err := json.Marshal(doc)
	if err != nil {
		p.status = err.Error()
		return
	}
	opt.Textures = maps.Clone(opt.Textures)
	opt.Filters = maps.Clone(opt.Filters)
	opt.VirtualTextures = maps.Clone(opt.VirtualTextures)
	ctx, cancel := context.WithCancel(context.Background())
	reply := make(chan previewResult, 1)
	p.cancel, p.pending = cancel, reply
	p.status = "Building preview"
	go func() {
		doc, err := materials.Decode(source)
		if err != nil {
			reply <- previewResult{err: err}
			return
		}
		var camera *lighting.CameraProgram
		if doc.Domain == materials.DomainCamera {
			select {
			case <-ctx.Done():
				return
			case <-time.After(90 * time.Millisecond):
			}
			ref, program, err := authoring.StudioPreview(ctx, ms.State{Doc: doc})
			if err != nil {
				reply <- previewResult{err: err}
				return
			}
			doc, camera = ref.Doc, program
			opt.PBR, opt.Blend, opt.AlphaCutoff = ref.PBR, ref.Blend, ref.Cutoff
		}
		r, opt := previewPlan(doc, opt, slot)
		r.camera = camera
		if r.err == nil && r.key != active {
			// Debounce structural edits. Numeric overrides never wait for
			// glslc, including when their values change on consecutive frames.
			select {
			case <-ctx.Done():
				return
			case <-time.After(90 * time.Millisecond):
			}
			r.data, r.err = authoring.BuildStudio(ctx, doc, opt)
		}
		if r.err == nil && len(pages) > 0 {
			r.err = r.prepareMasks(ctx, pages, masks)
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
	}
}

func (p *studioPreview) apply(r previewResult) error {
	if r.err != nil {
		return r.err
	}
	upload, err := p.stageMasks(r.writes)
	if err != nil {
		return err
	}
	if p.live != nil && p.live.key == r.key {
		if err := upload(); err != nil {
			return err
		}
		p.live.masks, p.live.camera = r.masks, r.camera
		return p.live.parameters(r.attrs)
	}
	if r.data.Program == nil {
		return fmt.Errorf("preview has no material program")
	}
	host := p.ed.Host()
	cache := host.MaterialCache()
	name := r.data.Program.Surface.Shader.Name
	mat, installed := cache.FindMaterial(name)
	if installed {
		err = mat.ReloadProgram(host.ShaderCache(), r.data)
	} else {
		mat, err = cache.InstallProgram(r.data)
	}
	if err != nil {
		return err
	}
	next := &previewSample{camera: r.camera, key: r.key, mat: mat, attrs: r.attrs, slot: r.slot, masks: r.masks}
	if err := p.draw(next); err != nil {
		return err
	}
	if err := upload(); err != nil {
		next.destroy()
		return err
	}
	p.live.destroy()
	p.live = next
	p.position()
	return nil
}
