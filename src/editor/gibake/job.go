// Copyright (c) 2015-present Brent Farris. MIT License.
package gibake

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/rendering/lighting"
)

func transportSettings(settings lighting.BakedGI) lighting.BakedGI {
	settings.Backend, settings.Debug, settings.Sampling = "", "", ""
	settings.Workers, settings.Strength = 0, 0
	settings.Enabled, settings.AutoPreview = false, false
	return settings
}

// SourceDigests are small, diagnostic-only summaries of validated inputs.
// The full fingerprint below also covers the underlying mesh buffers.
func SourceDigests(s *Scene, settings lighting.BakedGI) map[string]string {
	out := make(map[string]string)
	for key, input := range map[string]any{
		"bake settings": transportSettings(settings), "lights": s.Lights,
		"volumes": s.Volumes, "sky": s.Sky,
	} {
		data, _ := json.Marshal(input)
		out[key] = lighting.GIDigest(data)
	}
	geometry, materials := sha256.New(), sha256.New()
	g, m := json.NewEncoder(geometry), json.NewEncoder(materials)
	for _, item := range s.Instances {
		_ = g.Encode([]any{item.ID, item.Mesh, item.Model})
		_ = m.Encode(item.Material)
	}
	out["static geometry"] = fmt.Sprintf("%x", geometry.Sum(nil))
	out["materials"] = fmt.Sprintf("%x", materials.Sum(nil))
	return out
}

func Changes(b *lighting.GIBake, s *Scene, settings lighting.BakedGI) string {
	if len(b.Sources) == 0 {
		return "bake inputs"
	}
	var changes []string
	for key, digest := range SourceDigests(s, settings) {
		if digest != b.Sources[key] {
			changes = append(changes, key)
		}
	}
	if len(changes) == 0 {
		return "mesh buffers"
	}
	slices.Sort(changes)
	return strings.Join(changes, ", ")
}

// Fingerprint describes inputs to transport and placement, not the camera,
// debug visualization, live light state or geometry that only receives GI.
func Fingerprint(ctx context.Context, s *Scene, settings lighting.BakedGI) (string, error) {
	h := sha256.New()
	enc := json.NewEncoder(h)
	if err := enc.Encode(transportSettings(settings)); err != nil {
		return "", err
	}
	view := *s
	view.Warnings, view.Classifications, view.Instances = nil, nil, nil
	if err := enc.Encode(view); err != nil {
		return "", err
	}
	seen := make(map[string]bool)
	for _, item := range s.Instances {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		verts, indices := item.Vertices, item.Indices
		item.Vertices, item.Indices = nil, nil
		if err := enc.Encode(item); err != nil {
			return "", err
		}
		if item.Mesh != "" && seen[item.Mesh] {
			continue
		}
		seen[item.Mesh] = true
		if err := enc.Encode([2]int{len(verts), len(indices)}); err != nil {
			return "", err
		}
		for chunk := range slices.Chunk(verts, 4096) {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			if err := binary.Write(h, binary.LittleEndian, chunk); err != nil {
				return "", err
			}
		}
		for chunk := range slices.Chunk(indices, 16384) {
			if err := binary.Write(h, binary.LittleEndian, chunk); err != nil {
				return "", err
			}
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// Run uses one immutable input and one layout even if automatic device
// selection has to restart a failed batch on another backend.
func Run(ctx context.Context, s *Scene, settings lighting.BakedGI, preview bool, progress func(int, int)) (*lighting.GIBake, error) {
	return run(ctx, s, settings, preview, progress, NewGPU)
}

type gpuFactory func(context.Context, *Scene, string) (Tracer, error)

func run(ctx context.Context, s *Scene, settings lighting.BakedGI, preview bool, progress func(int, int), newGPU gpuFactory) (*lighting.GIBake, error) {
	if s == nil {
		return nil, errors.New("no Stage to bake")
	}
	if err := settings.Validate(); err != nil {
		return nil, err
	}
	settings = settings.Defaults("")
	fp, err := Fingerprint(ctx, s, settings)
	if err != nil {
		return nil, err
	}
	sources := SourceDigests(s, settings)
	plan, err := Layout(ctx, s, settings)
	if err != nil {
		return nil, err
	}
	if preview {
		settings.Samples = min(settings.Samples, 16)
		settings.Bounces = 1
	}
	paths := []string{settings.Backend}
	if settings.Backend == "auto" {
		paths = []string{"hardware", "compute", "cpu"}
	}
	var failures []string
	for _, backend := range paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var t Tracer
		if backend == "cpu" {
			t, err = NewCPU(ctx, s)
		} else {
			t, err = newGPU(ctx, s, backend)
		}
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", backend, err))
			continue
		}
		adapter := t.Adapter()
		results, err := func() ([]Result, error) {
			defer t.Close()
			return Solve(ctx, s, t, plan.Positions, settings, progress)
		}()
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", backend, err))
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		raw, err := plan.Encode(results)
		if err != nil {
			return nil, err
		}
		field, err := lighting.DecodeProbeField(raw)
		if err != nil {
			return nil, err
		}
		var count int
		for _, grid := range plan.Grids {
			n, _ := grid.Count()
			count += n
		}
		return &lighting.GIBake{
			Version: lighting.GIBakeVersion, Fingerprint: fp, Digest: lighting.GIDigest(raw), Sources: sources,
			Backend: backend, Adapter: adapter, Fallback: strings.Join(failures, "; "),
			Probes: count, Regions: int(field.Words[0]), Bytes: len(raw),
			Preview: preview, Field: field, Warnings: append(slices.Clone(s.Warnings), plan.Warnings...),
		}, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("GI bake failed: %s", strings.Join(failures, "; "))
}
