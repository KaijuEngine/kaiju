package lighting

import (
	"encoding/base64"
	"fmt"

	"kaijuengine.com/matrix"
)

// Reflections stores authoring data and immutable baked maps together. A
// profile can travel from the editor to a game without a file system lookup.
// An empty global map uses the procedural sky. The rotation is in degrees.
type Reflections struct {
	Enabled      bool               `json:"enabled"`
	Intensity    matrix.Float       `json:"intensity"`
	Rotation     matrix.Float       `json:"rotation"`
	NormalFilter matrix.Float       `json:"normalFilter"`
	Foliage      matrix.Float       `json:"foliage"`
	Map          string             `json:"map,omitempty"`
	Probes       [8]ReflectionProbe `json:"probes"`
}

// ReflectionProbe is a spherical local override. Its intensity is relative
// to the global multiplier. A radius of zero disables a probe.
type ReflectionProbe struct {
	Center    matrix.Vec3  `json:"center"`
	Radius    matrix.Float `json:"radius"`
	Intensity matrix.Float `json:"intensity"`
	Rotation  matrix.Float `json:"rotation"`
	Map       string       `json:"map,omitempty"`
}

func ReflectionPreset(name string) Reflections {
	r := Reflections{Enabled: name == "balanced" || name == "ultra", Intensity: 1, NormalFilter: .5, Foliage: .45}
	for i := range r.Probes {
		r.Probes[i].Intensity = 1
	}
	return r
}

// Three octahedral GGX maps per environment (10², 8², 5²) plus padding
// to a 16-byte boundary. The roughest lobe also supplies diffuse irradiance.
const ReflectionWords = 192

const backdropSide = 16
const BackdropWords = backdropSide * backdropSide
const reflectionChars = ReflectionWords * 4 / 3 * 4

func (r Reflections) Validate() error {
	if !(r.NormalFilter >= 0 && r.NormalFilter <= 1 && r.Foliage >= 0 && r.Foliage <= 1) {
		return fmt.Errorf("reflection normalFilter and foliage must be in [0,1]")
	}
	if err := validateReflection(r.Intensity, r.Rotation, r.Map); err != nil {
		return err
	}
	for i, p := range r.Probes {
		if p.Center.IsNaN() || p.Center.IsInf(0) || !(p.Radius >= 0 && p.Radius <= 100000) {
			return fmt.Errorf("probe %d requires a finite center and radius in [0,100000]", i)
		}
		if err := validateReflection(p.Intensity, p.Rotation, p.Map); err != nil {
			return fmt.Errorf("probe %d: %w", i, err)
		}
	}
	return nil
}

func validateReflection(intensity, rotation matrix.Float, encoded string) error {
	if !(intensity >= 0 && intensity <= 64 && rotation >= -360 && rotation <= 360) {
		return fmt.Errorf("reflection intensity must be in [0,64] and rotation in [-360,360]")
	}
	if encoded != "" {
		var raw [ReflectionWords * 4]byte
		if err := DecodeReflection(encoded, &raw); err != nil {
			return err
		}
	}
	return nil
}

// DecodeReflection checks the byte count before decoding into a caller-owned
// buffer so malformed or oversized maps cannot overflow the destination.
func DecodeReflection(encoded string, raw *[ReflectionWords * 4]byte) error {
	if len(encoded) > reflectionChars {
		var sky [BackdropWords * 4]byte
		if !DecodeBackdrop(encoded, &sky) {
			return fmt.Errorf("invalid world HDR backdrop")
		}
		encoded = encoded[:reflectionChars]
	}
	if len(encoded) == reflectionChars {
		n, err := base64.StdEncoding.Decode(raw[:], []byte(encoded))
		if err == nil && n == len(raw) {
			return nil
		}
	}
	return fmt.Errorf("invalid reflection map, import a Radiance HDR panorama")
}

// DecodeBackdrop returns false for legacy maps and probe-only imports.
func DecodeBackdrop(encoded string, raw *[BackdropWords * 4]byte) bool {
	if len(encoded) != reflectionChars+base64.StdEncoding.EncodedLen(len(raw)) {
		return false
	}
	n, err := base64.StdEncoding.Decode(raw[:], []byte(encoded[reflectionChars:]))
	return err == nil && n == len(raw)
}
