// Copyright (c) 2015-present Brent Farris. MIT License.
package lighting

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"strings"

	"kaijuengine.com/matrix"
)

// BakedGI controls sampling of an immutable field. Zero values preserve the
// behavior of older projects. Device choice and job controls are editor-only.
type BakedGI struct {
	Enabled     bool         `json:"enabled"`
	AutoPreview bool         `json:"autoPreview,omitempty"`
	Backend     string       `json:"backend,omitempty"`
	Sampling    string       `json:"sampling,omitempty"`
	Samples     int          `json:"samples,omitempty"`
	Bounces     int          `json:"bounces,omitempty"`
	Workers     int          `json:"workers,omitempty"`
	Seed        uint32       `json:"seed,omitempty"`
	MemoryMiB   int          `json:"memoryMiB,omitempty"`
	Spacing     matrix.Float `json:"spacing,omitempty"`
	Strength    matrix.Float `json:"strength,omitempty"`
	Debug       string       `json:"debug,omitempty"`
}

func (s BakedGI) Defaults(platform string) BakedGI {
	if s.MemoryMiB == 0 {
		if platform == "android" {
			s.MemoryMiB = 8
		} else {
			s.MemoryMiB = 32
		}
	}
	if s.Spacing == 0 {
		s.Spacing = 1
	}
	if s.Strength == 0 {
		s.Strength = 1
	}
	if s.Samples == 0 {
		s.Samples = 64
	}
	if s.Bounces == 0 {
		s.Bounces = 2
	}
	if s.Backend == "" {
		s.Backend = "auto"
	}
	if s.Sampling == "" {
		s.Sampling = "auto"
	}
	return s
}

func (s BakedGI) Validate() error {
	switch s.Sampling {
	case "", "auto", "pixel", "vertex":
	default:
		return errors.New("bakedGI.sampling must be auto, pixel or vertex")
	}
	switch s.Debug {
	case "", "off", "gi", "coverage":
	default:
		return errors.New("bakedGI.debug must be off, gi or coverage")
	}
	switch s.Backend {
	case "", "auto", "cpu", "compute", "hardware":
	default:
		return errors.New("bakedGI.backend must be auto, cpu, compute or hardware")
	}
	switch {
	case s.MemoryMiB < 0 || s.MemoryMiB > 512:
		return errors.New("bakedGI.memoryMiB must be 0 for automatic or 1 to 512")
	case s.Samples < 0 || s.Samples > 65536:
		return errors.New("bakedGI.samples must be 0 to 65536")
	case s.Bounces < 0 || s.Bounces > 16:
		return errors.New("bakedGI.bounces must be 0 to 16")
	case s.Workers < 0 || s.Workers > 1024:
		return errors.New("bakedGI.workers must be 0 to 1024")
	case s.Spacing != 0 && !(s.Spacing >= .01 && s.Spacing <= 1024):
		return errors.New("bakedGI.spacing must be 0 for automatic or 0.01 to 1024 metres")
	case !(s.Strength >= 0 && s.Strength <= 16):
		return errors.New("bakedGI.strength must be 0 to 16")
	}
	return nil
}

// GIBake is the small persisted manifest. Field belongs to a private draft or
// an editor preview. Packaged games read the binary product via the asset DB.
type GIBake struct {
	Sources     map[string]string `json:"sources,omitempty"`
	Version     int               `json:"version"`
	Fingerprint string            `json:"fingerprint"`
	Digest      string            `json:"digest"`
	Backend     string            `json:"backend"`
	Adapter     string            `json:"adapter,omitempty"`
	Fallback    string            `json:"fallback,omitempty"`
	Probes      int               `json:"probes"`
	Regions     int               `json:"regions"`
	Bytes       int               `json:"bytes"`
	Warnings    []string          `json:"warnings,omitempty"`
	Preview     bool              `json:"preview,omitempty"`
	Field       *ProbeField       `json:"-"`
}

const GIBakeVersion = 1

func (c Config) GIFor(stage, platform string) *GIBake {
	if b := c.GIBakes[stage+"@"+platform]; b != nil {
		return b
	}
	return c.GIBakes[stage+"@"]
}

// WithGI never mutates a previous draft, including entries held by undo.
func (c Config) WithGI(stage, platform string, b *GIBake) Config {
	c.GIBakes = maps.Clone(c.GIBakes)
	key := stage + "@" + platform
	if b == nil {
		delete(c.GIBakes, key)
		if len(c.GIBakes) == 0 {
			c.GIBakes = nil
		}
	} else {
		if c.GIBakes == nil {
			c.GIBakes = make(map[string]*GIBake)
		}
		c.GIBakes[key] = b
	}
	return c
}

func GIDigest(raw []byte) string { return fmt.Sprintf("%x", sha256.Sum256(raw)) }

func (b *GIBake) AssetKey() string { return "gi/" + b.Digest + ".kgi" }
func (b *GIBake) Path() string     { return "database/" + b.AssetKey() }

func (b *GIBake) Validate() error {
	if b == nil {
		return errors.New("missing GI bake")
	}
	if b.Preview {
		return errors.New("GI preview cannot replace a production bake")
	}
	if b.Version != GIBakeVersion || b.Bytes <= 0 || b.Bytes > MaxProbeBytes+8*MaxProbeRegions || b.Probes < 1 || b.Probes > MaxProbeBytes/32 || b.Regions < 1 || b.Regions > MaxProbeRegions {
		return errors.New("incomplete or incompatible GI bake")
	}
	for _, v := range []string{b.Digest, b.Fingerprint} {
		if len(v) != 64 || strings.Trim(v, "0123456789abcdef") != "" {
			return errors.New("invalid GI bake digest")
		}
	}
	return nil
}

func (b *GIBake) Decode(raw []byte) (*ProbeField, error) {
	if err := b.Validate(); err != nil {
		return nil, err
	}
	if len(raw) != b.Bytes || GIDigest(raw) != b.Digest {
		return nil, errors.New("GI payload does not match its manifest")
	}
	field, err := DecodeProbeField(raw)
	if err != nil {
		return nil, err
	}
	if int(field.Words[0]) != b.Regions || ProbeBytes(b.Regions, b.Probes) != 4*len(field.Words) {
		return nil, errors.New("GI region counts do not match the manifest")
	}
	return field, nil
}

// ReadField resolves a draft or the saved editor product without loading every
// Stage's lighting when opening a project.
func (b *GIBake) ReadField(files interface{ ReadFile(string) ([]byte, error) }) (*ProbeField, error) {
	if b != nil && b.Field != nil {
		return b.Field, nil
	}
	if err := b.Validate(); err != nil {
		return nil, err
	}
	raw, err := files.ReadFile(b.Path())
	if err != nil {
		return nil, err
	}
	return b.Decode(raw)
}

func (b *GIBake) Load(db interface{ Read(string) ([]byte, error) }) (*ProbeField, error) {
	if b != nil && b.Field != nil {
		return b.Field, nil
	}
	if err := b.Validate(); err != nil {
		return nil, err
	}
	raw, err := db.Read(b.AssetKey())
	if err != nil {
		return nil, err
	}
	return b.Decode(raw)
}
