// Package lighting defines the portable game, editor and automation settings.
// Profiles are values so a render frame never borrows mutable authoring data.
package lighting

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"strings"

	"kaijuengine.com/matrix"
)

const AssetKey = "lighting.json"
const ProjectPath = "database/" + AssetKey

type Profile struct {
	BakedGI BakedGI `json:"bakedGI,omitzero"`
	// MaxAnisotropy limits mipmapped material filtering in this view.
	// Zero preserves the device default. One selects trilinear filtering.
	MaxAnisotropy int `json:"maxAnisotropy,omitempty"`
	// The streaming atlas target and page issue rate are shared by active
	// views on a device. Zero selects the platform default.
	StreamingPoolMiB           int  `json:"streamingPoolMiB,omitempty"`
	StreamingCompression       bool `json:"streamingCompression,omitempty"`
	StreamingCompressedPoolMiB int  `json:"streamingCompressedPoolMiB,omitempty"`
	StreamingUploadsPerFrame   int  `json:"streamingUploadsPerFrame,omitempty"`
	// GITargetFPS sets the editor's frame budget. Zero selects auto.
	GITargetFPS int `json:"giTargetFPS,omitempty"`
	// Deprecated: Local lighting is automatic. Retain the field for callers
	// and the strict JSON reader, including old profiles that explicitly set false.
	Clustered   bool         `json:"clustered,omitempty"`
	Atmosphere  Atmosphere   `json:"atmosphere"`
	Reflections Reflections  `json:"reflections"`
	Post        Post         `json:"post"`
	Skylight    Skylight     `json:"skylight"`
	RayTracing  RayTracing   `json:"rayTracing"`
	Enabled     bool         `json:"enabled"`
	Near        matrix.Float `json:"near"`
	Distance    matrix.Float `json:"distance"`
	MemoryMiB   int          `json:"memoryMiB"`
	Stable      bool         `json:"stable"`
	MinRadius   matrix.Float `json:"minRadius"`
	Cache       bool         `json:"cache"`
	Blend       matrix.Float `json:"blend"`
	Contact     matrix.Float `json:"contact"`
	Detail      matrix.Float `json:"detail"`
	Pages       int          `json:"pages"`
	OverrideSun bool         `json:"overrideSun"`
	Azimuth     matrix.Float `json:"azimuth"`
	Elevation   matrix.Float `json:"elevation"`
	Debug       string       `json:"debug"`
}

// Config holds full profile snapshots. Stage wins over platform, with an
// optional combined override for an individual stage on one platform.
type Config struct {
	GIBakes   map[string]*GIBake `json:"giBakes,omitempty"`
	Bakes     map[string]*Bake   `json:"bakes,omitempty"`
	Default   Profile            `json:"default"`
	Overrides map[string]Profile `json:"overrides,omitempty"`
}

func Preset(name string) (Profile, error) {
	p := Profile{Enabled: true, Clustered: true, Near: 64, Distance: 320, MemoryMiB: 96, Cache: true, MinRadius: 10, Pages: 0, Blend: .1, Detail: 1, Azimuth: 45, Elevation: 40, Debug: "off"}
	switch name {
	case "balanced":
		p.Near, p.MinRadius, p.Detail = 44, 18, .65
	case "performance":
		p.Near, p.Distance, p.MemoryMiB, p.Detail, p.Pages = 32, 128, 64, .5, 0
	case "ultra":
		p.MinRadius = 0
		p.Near, p.Distance, p.Contact, p.Pages = 128, 1024, .35, 0
	case "off", "2d":
		p.Enabled = false
	default:
		return Profile{}, fmt.Errorf("unknown lighting preset %q", name)
	}
	p.Skylight = SkyPreset(name)
	p.Atmosphere = AtmospherePreset(name)
	p.Reflections = ReflectionPreset(name)
	p.Post = PostPreset(name)
	return p, nil
}
func Default() Config { p, _ := Preset("balanced"); return Config{Default: p} }

func (p Profile) Validate() error {
	if err := p.BakedGI.Validate(); err != nil {
		return err
	}
	switch p.MaxAnisotropy {
	case 0, 1, 2, 4, 8, 16:
	default:
		return fmt.Errorf("maxAnisotropy must be 0, 1, 2, 4, 8 or 16")
	}
	if p.GITargetFPS < 0 || p.GITargetFPS > 1000 {
		return fmt.Errorf("giTargetFPS must be 0 for auto or 1 to 1000")
	}
	if p.StreamingPoolMiB < 0 || p.StreamingPoolMiB > 4096 {
		return fmt.Errorf("streamingPoolMiB must be 0 for auto or 1 to 4096")
	}
	if p.StreamingCompressedPoolMiB < 0 || p.StreamingCompressedPoolMiB > 4096 {
		return fmt.Errorf("streamingCompressedPoolMiB must be 0 to share the atlas budget or 1 to 4096")
	}
	if p.StreamingUploadsPerFrame < 0 || p.StreamingUploadsPerFrame > 1024 {
		return fmt.Errorf("streamingUploadsPerFrame must be 0 for auto or 1 to 1024")
	}
	if err := p.RayTracing.Validate(); err != nil {
		return err
	}
	if err := p.Atmosphere.Validate(); err != nil {
		return err
	}
	if err := p.Reflections.Validate(); err != nil {
		return err
	}
	if err := p.Post.Validate(); err != nil {
		return err
	}
	if err := p.Skylight.Validate(); err != nil {
		return err
	}
	for _, v := range []matrix.Float{p.Near, p.Distance, p.Contact, p.Blend, p.Detail, p.MinRadius, p.Azimuth, p.Elevation} {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return fmt.Errorf("lighting values must be finite")
		}
	}
	switch {
	case p.Near <= 0 || p.Distance <= p.Near || p.Distance > 100000:
		return fmt.Errorf("require 0 < near < distance <= 100000")
	case p.MemoryMiB != 32 && p.MemoryMiB != 64 && p.MemoryMiB != 96:
		return fmt.Errorf("choose 32, 64 or 96 MiB of directional depth")
	case p.Blend < 0 || p.Blend > .4 || p.Contact < 0 || p.Contact > 5:
		return fmt.Errorf("blend must be 0 to 0.4 and contact 0 to 5 m")
	case p.Detail < .125 || p.Detail > 4:
		return fmt.Errorf("detail must be 0.125 to 4")
	case p.MinRadius < 0 || p.MinRadius > 64:
		return fmt.Errorf("minimum radius must be 0 to 64 texels")
	case p.Pages < 0 || p.Pages > 1024:
		return fmt.Errorf("pages must be 0 to 1024")
	case p.Elevation < -90 || p.Elevation > 90 || p.Azimuth < -360 || p.Azimuth > 360:
		return fmt.Errorf("invalid sun angles")
	case p.Debug != "off" && p.Debug != "cascades" && p.Debug != "contact":
		return fmt.Errorf("debug must be off, cascades or contact")
	}
	return nil
}
func (p Profile) Cascades() int {
	if !p.Enabled {
		return 0
	}
	return p.MemoryMiB / 32
}
func (p Profile) Sun() matrix.Vec3 {
	a, e := matrix.Deg2Rad(p.Azimuth), matrix.Deg2Rad(p.Elevation)
	return matrix.Vec3{-matrix.Sin(a) * matrix.Cos(e), -matrix.Sin(e), matrix.Cos(a) * matrix.Cos(e)}
}

// Allow room outside the receiver frustum for upstream occluders.
func (p Profile) CasterDistance() matrix.Float { return 1.5 * p.Distance }
func (p Profile) DetailScale() matrix.Float    { return p.Detail * 1536 }
func (c Config) Resolve(stage, platform string) Profile {
	stage, platform = c.Scope(stage, platform)
	if stage != "" || platform != "" {
		return c.Overrides[stage+"@"+platform]
	}
	return c.Default
}
func (c Config) With(stage, platform string, p Profile, remove bool) Config {
	p.Clustered = true
	if stage == "" && platform == "" {
		c.Default = p
		return c
	}
	m := make(map[string]Profile, len(c.Overrides)+1)
	for k, v := range c.Overrides {
		m[k] = v
	}
	key := stage + "@" + platform
	if remove {
		delete(m, key)
		if stage != "" && c.Bakes[key] != nil {
			c = c.WithBake(stage, platform, nil)
		}
		if c.GIBakes[key] != nil {
			c = c.WithGI(stage, platform, nil)
		}
	} else {
		m[key] = p
	}
	if len(m) == 0 {
		m = nil
	}
	c.Overrides = m
	return c
}

// Scope returns the stage and platform of the active override for editing.
func (c Config) Scope(stage, platform string) (string, string) {
	if _, ok := c.Overrides[stage+"@"+platform]; ok {
		return stage, platform
	}
	if _, ok := c.Overrides[stage+"@"]; ok {
		return stage, ""
	}
	if _, ok := c.Overrides["@"+platform]; ok {
		return "", platform
	}
	return "", ""
}

// Reserve the largest depth set the packaged game may switch to.
func (c Config) Capacity() int {
	n := c.Default.Cascades()
	for _, p := range c.Overrides {
		n = max(n, p.Cascades())
	}
	return n
}

// CapacityFor excludes other platforms' overrides from startup allocation.
func (c Config) CapacityFor(platform string) int {
	n := c.Resolve("", platform).Cascades()
	for key := range c.Overrides {
		stage, _, _ := strings.Cut(key, "@")
		n = max(n, c.Resolve(stage, platform).Cascades())
	}
	return n
}

func ReadProject(files interface{ ReadFile(string) ([]byte, error) }) (Config, error) {
	data, err := files.ReadFile(ProjectPath)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Config{}, err
	}
	return Decode(data)
}
func ValidPlatform(platform string) bool {
	switch platform {
	case "", "windows", "linux", "darwin", "android", "js":
		return true
	}
	return false
}
func Decode(data []byte) (Config, error) {
	var c Config
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&c); err != nil {
		return Config{}, err
	}
	if d.Decode(new(any)) != io.EOF {
		return Config{}, fmt.Errorf("trailing lighting data")
	}
	// Older profiles omitted the key when false. Migrate all scopes equally.
	c.Default.Clustered = true
	// Keep unconfigured ray tracing at zero so the game's defaults still apply.
	if c.Default.RayTracing != (RayTracing{}) {
		c.Default.RayTracing = c.Default.RayTracing.WithIndirectDefaults()
	}
	if err := c.Default.Validate(); err != nil {
		return Config{}, err
	}
	if c.Default.Skylight.Mode == "baked" {
		return Config{}, fmt.Errorf("baked skylight needs a stage override")
	}
	for id, b := range c.Bakes {
		stage, platform, found := strings.Cut(id, "@")
		if !found || stage == "" || !ValidPlatform(platform) || !b.valid() {
			return Config{}, fmt.Errorf("invalid visibility bake %q", id)
		}
	}
	for name, p := range c.Overrides {
		stage, platform, found := strings.Cut(name, "@")
		if !found || (stage == "" && platform == "") || !ValidPlatform(platform) {
			return Config{}, fmt.Errorf("invalid lighting scope %q", name)
		}
		if p.Skylight.Mode == "baked" && (stage == "" || !c.BakeFor(stage, platform).Matches(p.Skylight)) {
			return Config{}, fmt.Errorf("%s: bake this stage with the selected grid and transmission before saving", name)
		}
		if err := p.Validate(); err != nil {
			return Config{}, fmt.Errorf("%s: %w", name, err)
		}
		if p.RayTracing != (RayTracing{}) {
			p.RayTracing = p.RayTracing.WithIndirectDefaults()
		}
		p.Clustered = true
		c.Overrides[name] = p
	}
	return c, nil
}
