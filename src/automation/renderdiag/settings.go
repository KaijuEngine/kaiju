// Package renderdiag shares on-demand lighting controls and measurements
// between authoring sessions and the development game driver.
package renderdiag

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"kaijuengine.com/rendering/lighting"
)

type Args = map[string]any

const GIHelp = `Set maxAnisotropy at the top level to 0 for device defaults, 1 for trilinear filtering or 2, 4, 8 or 16 for an anisotropy limit. Device and application limits still apply. giTargetFPS is an editor budget reference (0 for auto or 1 to 1000), with no frame cap.
Use platform="js" for WebGPU. The browser loads the Stage-wide bake unless a WebGPU override is saved. Automatic sampling uses vertex probes on WebGPU.
Use bakedGI={quality="high"} to set tracing samples and bounces. Choose draft, medium, high or production. Explicit samples or bounces override a preset. Spacing, backend and platform budgets stay unchanged.
Use bakedGI={sampling="auto"} for automatic selection, "vertex" for lighting interpolated from mesh vertices or "pixel" for finer detail on large faces. Switching sampling modes uses the same bake.
Set streamingPoolMiB (1 to 4096) for the shared streaming texture atlas target and streamingUploadsPerFrame (1 to 1024) for the page issue limit. Zero selects platform defaults. Active coarse pages are always retained.
Enable streamingCompression for block-compressed atlases on supported devices. Set streamingCompressedPoolMiB to 0 to share the atlas target or 1 to 4096 for a separate compressed pool.
Changing rayTracing.quality on a configured profile keeps its GI settings and master switch unless quality is off. Use enabled=true to turn rays on. Set giQuality to low, medium, high, ultra or custom. Custom uses indirectSamples (1 to 4), which also controls reflection samples.
With GI enabled, preview rayTracing={debug="gi"} or {debug="coverage"}. Restore the previous debug value after inspection. Other views are off, shadows, ao, reflections, raw and filtered. Check render.capabilities() for softwareGI and foliageEnabled. Software GI cannot use the dedicated pipeline.`

// Options excludes authoring scope and persistence. Runtime overrides and
// private comparisons use exactly the same profile edits as the editor.
type Options struct {
	Preset                     string `json:"preset"`
	MaxAnisotropy              *int   `json:"maxAnisotropy"`
	GITargetFPS                *int   `json:"giTargetFPS"`
	StreamingPoolMiB           *int   `json:"streamingPoolMiB"`
	StreamingCompression       *bool  `json:"streamingCompression"`
	StreamingCompressedPoolMiB *int   `json:"streamingCompressedPoolMiB"`
	StreamingUploadsPerFrame   *int   `json:"streamingUploadsPerFrame"`
	Shadows                    Args   `json:"shadows"`
	Skylight                   Args   `json:"skylight"`
	BakedGI                    Args   `json:"bakedGI"`
	Atmosphere                 Args   `json:"atmosphere"`
	Reflections                Args   `json:"reflections"`
	Post                       Args   `json:"post"`
	RayTracing                 Args   `json:"rayTracing"`
}

func Patch(p lighting.Profile, fields Args) (lighting.Profile, error) {
	var opts Options
	if err := Decode(fields, &opts); err != nil {
		return p, err
	}
	return opts.Apply(p)
}

func (opts Options) Apply(p lighting.Profile) (lighting.Profile, error) {
	if opts.Preset != "" {
		var err error
		p, err = lighting.Preset(opts.Preset)
		if err != nil {
			return lighting.Profile{}, err
		}
	}
	// Omission keeps the existing value. Zero explicitly restores automatic selection.
	if opts.MaxAnisotropy != nil {
		p.MaxAnisotropy = *opts.MaxAnisotropy
	}
	if opts.GITargetFPS != nil {
		p.GITargetFPS = *opts.GITargetFPS
	}
	if opts.StreamingPoolMiB != nil {
		p.StreamingPoolMiB = *opts.StreamingPoolMiB
	}
	if opts.StreamingCompression != nil {
		p.StreamingCompression = *opts.StreamingCompression
	}
	if opts.StreamingCompressedPoolMiB != nil {
		p.StreamingCompressedPoolMiB = *opts.StreamingCompressedPoolMiB
	}
	if opts.StreamingUploadsPerFrame != nil {
		p.StreamingUploadsPerFrame = *opts.StreamingUploadsPerFrame
	}
	if opts.Skylight != nil && p.Skylight.Resolution == 0 {
		p.Skylight = lighting.SkyPreset("balanced")
	}
	if len(opts.Post) > 0 && p.Post == (lighting.Post{}) {
		p.Post = lighting.PostPreset("off")
	}
	if len(opts.RayTracing) > 0 {
		if opts.RayTracing["giQuality"] == "" {
			return lighting.Profile{}, errors.New("giQuality cannot be empty")
		}
		if quality, ok := opts.RayTracing["quality"].(string); ok {
			preset, err := p.RayTracing.WithBaseQuality(quality)
			if err != nil {
				return lighting.Profile{}, err
			}
			p.RayTracing = preset
		} else if p.RayTracing == (lighting.RayTracing{}) {
			p.RayTracing, _ = lighting.RayTracingPreset("medium")
			p.RayTracing.Enabled = false
		} else if p.RayTracing.Quality == "off" && opts.RayTracing["enabled"] == true {
			p.RayTracing.Quality = "medium"
		}
		p.RayTracing = p.RayTracing.WithIndirectDefaults()
	}
	// Expand the preset first, so explicit sample and bounce counts win.
	if q, ok := opts.BakedGI["quality"]; ok {
		name, _ := q.(string)
		if err := p.BakedGI.SetQuality(name); err != nil {
			return lighting.Profile{}, err
		}
		patch := Args{}
		for k, v := range opts.BakedGI {
			if k != "quality" {
				patch[k] = v
			}
		}
		opts.BakedGI = patch
	}
	for _, block := range []struct {
		key   string
		patch Args
		dst   any
	}{
		{"shadows", opts.Shadows, &p}, {"skylight", opts.Skylight, &p.Skylight},
		{"bakedGI", opts.BakedGI, &p.BakedGI},
		{"rayTracing", opts.RayTracing, &p.RayTracing},
		{"atmosphere", opts.Atmosphere, &p.Atmosphere}, {"reflections", opts.Reflections, &p.Reflections}, {"post", opts.Post, &p.Post},
	} {
		if err := PatchGroup(block.key, block.patch, block.dst); err != nil {
			return lighting.Profile{}, err
		}
	}
	if opts.Skylight != nil && p.Skylight.Debug != "off" {
		p.Debug = "off"
	} else if opts.Shadows != nil && p.Debug != "off" && p.Skylight.Active() {
		p.Skylight.Debug = "off"
	}
	if err := p.Validate(); err != nil {
		return lighting.Profile{}, err
	}
	// Accept old boolean patches, but return the same automatic behavior in
	// authoring, private comparisons and the running game's driver.
	p.Clustered = true
	return p, nil
}

func Decode(a Args, v any) error {
	data, err := json.Marshal(a)
	if err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err = d.Decode(v); err != nil {
		return fmt.Errorf("lighting: %w", err)
	}
	return nil
}

// Decode each touched slot separately. Decoding a partial list directly into
// a Go array would erase the remaining probes and silently drop extra slots.
func PatchGroup(group string, patch Args, dst any) error {
	if len(patch) == 0 {
		return nil
	}
	v := reflect.ValueOf(dst).Elem()
	for key, value := range patch {
		if group == "shadows" && (key == "maxAnisotropy" || key == "giTargetFPS" || strings.HasPrefix(key, "streaming")) {
			return fmt.Errorf("%s is a top-level lighting setting", key)
		}
		var field reflect.Value
		for i := range v.NumField() {
			name, _, _ := strings.Cut(v.Type().Field(i).Tag.Get("json"), ",")
			if name == key && name != "" {
				field = v.Field(i)
				break
			}
		}
		if !field.IsValid() || field.Kind() == reflect.Struct || value == nil {
			return fmt.Errorf("invalid %s setting %q", group, key)
		}
		if key == "map" || key == "lut" {
			return errors.New("use render.environment or render.lut to import or clear baked data")
		}
		// Camera passes are a complete ordered list. Decode atomically via
		// CameraStack, including an empty Lua table to clear the list.
		if field.Type() == reflect.TypeOf(lighting.CameraStack{}) {
			if empty, ok := value.(Args); ok && len(empty) == 0 {
				patch[key] = []any{}
			}
			continue
		}
		if field.Kind() != reflect.Array {
			continue
		}
		items, ok := value.([]any)
		if !ok || len(items) > field.Len() || len(items) == 0 {
			return fmt.Errorf("%s.%s expects 1 to %d items", group, key, field.Len())
		}
		if field.Type().Elem().Kind() != reflect.Struct {
			if len(items) != field.Len() {
				return fmt.Errorf("%s.%s expects %d coordinates", group, key, field.Len())
			}
			continue
		}
		for i, item := range items {
			fields, ok := item.(Args)
			if !ok {
				return fmt.Errorf("%s.%s[%d] expects a table", group, key, i+1)
			}
			if err := PatchGroup(key, fields, field.Index(i).Addr().Interface()); err != nil {
				return err
			}
		}
		delete(patch, key)
	}
	return Decode(patch, dst)
}

// Override the baked payload fields with presence flags in Lua and MCP.
type probeReport struct {
	lighting.ReflectionProbe
	Map bool `json:"map"`
}
type profileReport struct {
	lighting.Profile
	// Report automatic settings as explicit zeros even when omitted on disk.
	MaxAnisotropy              int  `json:"maxAnisotropy"`
	GITargetFPS                int  `json:"giTargetFPS"`
	StreamingPoolMiB           int  `json:"streamingPoolMiB"`
	StreamingCompression       bool `json:"streamingCompression"`
	StreamingCompressedPoolMiB int  `json:"streamingCompressedPoolMiB"`
	StreamingUploadsPerFrame   int  `json:"streamingUploadsPerFrame"`
	Reflections                struct {
		lighting.Reflections
		Map    bool          `json:"map"`
		Probes []probeReport `json:"probes"`
	} `json:"reflections"`
	Post struct {
		lighting.Post
		LUT bool `json:"lut"`
	} `json:"post"`
}

func Settings(p lighting.Profile) any {
	p.Clustered = true
	r := profileReport{Profile: p, MaxAnisotropy: p.MaxAnisotropy, GITargetFPS: p.GITargetFPS}
	r.StreamingPoolMiB, r.StreamingUploadsPerFrame = p.StreamingPoolMiB, p.StreamingUploadsPerFrame
	r.StreamingCompression, r.StreamingCompressedPoolMiB = p.StreamingCompression, p.StreamingCompressedPoolMiB
	r.Post.Post, r.Post.LUT = p.Post, p.Post.LUT != ""
	r.Reflections.Reflections, r.Reflections.Map = p.Reflections, p.Reflections.Map != ""
	for _, probe := range p.Reflections.Probes {
		r.Reflections.Probes = append(r.Reflections.Probes, probeReport{probe, probe.Map != ""})
	}
	return r
}
