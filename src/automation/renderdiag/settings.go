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

// Options excludes authoring scope and persistence. Runtime overrides and
// private comparisons use exactly the same profile edits as the editor.
type Options struct {
	Preset      string `json:"preset"`
	Shadows     Args   `json:"shadows"`
	Skylight    Args   `json:"skylight"`
	Atmosphere  Args   `json:"atmosphere"`
	Reflections Args   `json:"reflections"`
	Post        Args   `json:"post"`
	RayTracing  Args   `json:"rayTracing"`
	SurfaceGI   Args   `json:"surfaceGI"`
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
	if opts.Skylight != nil && p.Skylight.Resolution == 0 {
		p.Skylight = lighting.SkyPreset("balanced")
	}
	if len(opts.Post) > 0 && p.Post == (lighting.Post{}) {
		p.Post = lighting.PostPreset("off")
	}
	if orders, ok := opts.SurfaceGI["orders"]; ok {
		// Apply the mode first so a downgrade clears inherited flags,
		// while invalid flags explicitly supplied below still fail.
		var mode struct{ Orders int }
		if err := Decode(Args{"orders": orders}, &mode); err != nil {
			return lighting.Profile{}, err
		}
		p.SurfaceGI = p.SurfaceGI.WithOrders(mode.Orders)
	}
	if len(opts.RayTracing) > 0 {
		if quality, ok := opts.RayTracing["quality"].(string); ok {
			preset, err := lighting.RayTracingPreset(quality)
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
	for _, block := range []struct {
		key   string
		patch Args
		dst   any
	}{
		{"shadows", opts.Shadows, &p}, {"skylight", opts.Skylight, &p.Skylight},
		{"rayTracing", opts.RayTracing, &p.RayTracing},
		{"surfaceGI", opts.SurfaceGI, &p.SurfaceGI},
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
	// Always expose the disabled controls to scripts, even when the
	// corresponding saved profile predates surface GI.
	SurfaceGI   lighting.SurfaceGI `json:"surfaceGI"`
	Reflections struct {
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
	r := profileReport{Profile: p, SurfaceGI: p.SurfaceGI}
	r.Post.Post, r.Post.LUT = p.Post, p.Post.LUT != ""
	r.Reflections.Reflections, r.Reflections.Map = p.Reflections, p.Reflections.Map != ""
	for _, probe := range p.Reflections.Probes {
		r.Reflections.Probes = append(r.Reflections.Probes, probeReport{probe, probe.Map != ""})
	}
	return r
}
