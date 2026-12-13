// A transform clip maps seconds to local entity transforms. Authoring and
// runtime playback use the same sampler, independent of the renderer.
package tweening

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"kaijuengine.com/matrix"
)

const MaxTransformKeys = 4096

// TransformKey stores independent position, Euler rotation (degrees), and
// scale channels. Interpolation applies from this key to the next key on
// each specified channel. A nil channel leaves its curve alone.
type TransformKey struct {
	Time          float64      `json:"time"`
	Position      *matrix.Vec3 `json:"position,omitempty"`
	Rotation      *matrix.Vec3 `json:"rotation,omitempty"`
	Scale         *matrix.Vec3 `json:"scale,omitempty"`
	Interpolation string       `json:"interpolation"`
}

type TransformClip struct {
	Name      string         `json:"name"`
	Mode      string         `json:"mode"`
	Speed     float64        `json:"speed"`
	Autoplay  bool           `json:"autoplay"`
	Keyframes []TransformKey `json:"keyframes"`
}

type TransformPose struct {
	Position matrix.Vec3 `json:"position"`
	Rotation matrix.Vec3 `json:"rotation"`
	Scale    matrix.Vec3 `json:"scale"`
}

func (c TransformClip) Duration() float64 {
	if len(c.Keyframes) == 0 {
		return 0
	}
	return c.Keyframes[len(c.Keyframes)-1].Time
}

func (c TransformClip) Validate() error {
	if strings.TrimSpace(c.Name) == "" || len(c.Name) > 128 {
		return errors.New("timeline name must have 1 to 128 bytes")
	}
	if !(c.Speed > 0 && c.Speed <= 1000) {
		return errors.New("timeline speed must be greater than 0 and at most 1000")
	}
	switch c.Mode {
	case "once", "loop", "pingpong":
	default:
		return errors.New("timeline mode must be once, loop or pingpong")
	}
	if len(c.Keyframes) == 0 || len(c.Keyframes) > MaxTransformKeys {
		return fmt.Errorf("expected 1 to %d keyframes", MaxTransformKeys)
	}
	first := c.Keyframes[0]
	if first.Time != 0 || first.Position == nil || first.Rotation == nil || first.Scale == nil {
		return errors.New("timeline requires a complete initial pose at time 0")
	}
	for i, key := range c.Keyframes {
		if !(key.Time >= 0 && key.Time <= 86400) || (i > 0 && key.Time <= c.Keyframes[i-1].Time) {
			return fmt.Errorf("keyframe %d needs a unique increasing time from 0 to 86400 seconds", i+1)
		}
		switch key.Interpolation {
		case "step", "linear", "smooth":
		default:
			return fmt.Errorf("keyframe %d interpolation must be step, linear or smooth", i+1)
		}
		if key.Position == nil && key.Rotation == nil && key.Scale == nil {
			return fmt.Errorf("keyframe %d needs a transform channel", i+1)
		}
		for _, p := range []*matrix.Vec3{key.Position, key.Rotation, key.Scale} {
			if p != nil && (p.IsNaN() || p.IsInf(0)) {
				return fmt.Errorf("keyframe %d requires finite vectors", i+1)
			}
		}
	}
	return nil
}

// PlaybackTime maps speed-adjusted elapsed seconds to clip time. A single key is a
// constant pose, including when it is configured to loop.
func (c TransformClip) PlaybackTime(t float64) float64 {
	d := c.Duration()
	if d <= 0 || t <= 0 {
		return 0
	}
	switch c.Mode {
	case "loop":
		return math.Mod(t, d)
	case "pingpong":
		t = math.Mod(t, 2*d)
		if t > d {
			return 2*d - t
		}
	}
	return min(t, d)
}

type transformPoint struct {
	time          float64
	value         matrix.Vec3
	interpolation string
}
type transformChannel []transformPoint
type TransformSampler struct{ position, rotation, scale transformChannel }

// Compile builds immutable per-channel indices for allocation-free sampling.
func (c TransformClip) Compile() (TransformSampler, error) {
	if err := c.Validate(); err != nil {
		return TransformSampler{}, err
	}
	var s TransformSampler
	for _, k := range c.Keyframes {
		s.position.add(k, k.Position)
		s.rotation.add(k, k.Rotation)
		s.scale.add(k, k.Scale)
	}
	return s, nil
}
func (ch *transformChannel) add(k TransformKey, v *matrix.Vec3) {
	if v != nil {
		*ch = append(*ch, transformPoint{k.Time, *v, k.Interpolation})
	}
}
func (ch transformChannel) sample(t float64) matrix.Vec3 {
	i, exact := slices.BinarySearchFunc(ch, t, func(p transformPoint, t float64) int { return cmp.Compare(p.time, t) })
	if i == len(ch) {
		return ch[i-1].value
	}
	if exact || i == 0 {
		return ch[i].value
	}
	p, q := ch[i-1], ch[i]
	u := matrix.Float((t - p.time) / (q.time - p.time))
	switch p.interpolation {
	case "step":
		return p.value
	case "smooth":
		u = u * u * (3 - 2*u)
	}
	return p.value.Scale(1 - u).Add(q.value.Scale(u))
}

// Sample clamps to the ends of the clip. Use PlaybackTime to apply looping.
func (s TransformSampler) Sample(t float64) TransformPose {
	return TransformPose{s.position.sample(t), s.rotation.sample(t), s.scale.sample(t)}
}
