package lighting

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"kaijuengine.com/matrix"
)

// Camera passes run in list order on display RGB after grading, before overlays.
// Keep the snapshot comparable and independent of both UI and JSON storage.
const MaxCameraPasses = 8

type CameraStack [MaxCameraPasses]CameraPass

const CameraGraph = "cameraEffect"

// CameraProgram lives in a cooked Studio asset. Only the project asset ID
// travels in lighting profiles. Studio previews supply an immutable program.
type CameraProgram struct {
	Version int
	Code    []byte
	SHA256  string
	History bool
}

var cameraAssetID = regexp.MustCompile("^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$")

// PreviewProfile isolates one draft on a copy of the preview rig. A nil
// program leaves the ordinary material preview untouched.
func (program *CameraProgram) PreviewProfile(p Profile) Profile {
	if program == nil {
		return p
	}
	if p.Post == (Post{}) {
		p.Post = PostPreset("balanced")
	}
	pass, _ := NewCameraPass("studio", CameraGraph)
	pass.Preview = program
	p.Post.Enabled = true
	p.Post.BypassPasses = false
	p.Post.Passes = CameraStack{pass}
	return p
}

type CameraPass struct {
	Asset      string
	Preview    *CameraProgram
	ID, Effect string
	Disabled   bool
	Values     matrix.Vec4
}

type CameraControl struct {
	Key     string       `json:"key"`
	Label   string       `json:"label"`
	Min     matrix.Float `json:"min"`
	Max     matrix.Float `json:"max"`
	Default matrix.Float `json:"default"`
	Help    string       `json:"help"`
}

type CameraEffect struct {
	Key      string          `json:"key"`
	Label    string          `json:"label"`
	Help     string          `json:"help"`
	Controls []CameraControl `json:"controls"`
	// Kernel and control order match camera.comp. Only names are persisted.
	Kernel uint32 `json:"-"`
}

var cameraEffects = []CameraEffect{
	{"lensDistortion", "Lens distortion", "Negative bends lines outward, positive inward. Zoom crops the frame.", []CameraControl{
		{"amount", "Bend", -.5, .5, -.12, "Bends straight lines outward at negative values and inward at positive values. Zero keeps lines straight."},
		{"zoom", "Zoom", 1, 2, 1, "Magnifies the image around its center. A value of 1 keeps the original framing and higher values crop the edges."},
	}, 1},
	{"filmGrain", "Film grain", "Monochrome grain. Set rate to zero for a fixed pattern.", []CameraControl{
		{"amount", "Strength", 0, 1, .15, "Scales the brightness variation of monochrome grain. It is strongest in the midtones. Zero removes the grain."},
		{"size", "Size (px)", 1, 8, 1, "Sets the width and height of a grain cell in pixels. Larger values produce coarser grain."},
		{"rate", "Frames/s", 0, 120, 24, "Sets how many times per second the grain pattern changes. Zero freezes the pattern."},
		{"seed", "Seed", 0, 65535, 0, "Selects the starting noise pattern. Use the same seed and time to reproduce the same grain."},
	}, 2},
	{"pixelate", "Pixelate", "Sample the center of each square block.", []CameraControl{
		{"size", "Block (px)", 1, 128, 6, "Sets the side length of each square block in pixels. Every pixel in a block takes the color at its center."},
	}, 3},
	{"blur", "Soft blur", "Blend the neighboring pixels into the image.", []CameraControl{
		{"radius", "Radius (px)", 0, 4, 1, "Sets the spread of the blur samples in pixels. Larger values soften wider details. Zero keeps the image sharp."},
		{"amount", "Mix", 0, 1, 1, "Blends the blurred image with the input. Zero keeps the input and 1 shows only the blur."},
	}, 4},
	{"sharpen", "Sharpen", "Increase contrast at edges.", []CameraControl{
		{"amount", "Strength", 0, 2, .4, "Boosts the difference between each pixel and its neighbors. Higher values emphasize edges. Zero leaves the image unchanged."},
	}, 5},
	{"chromaticAberration", "Chromatic aberration", "Separate red and blue toward the frame edges.", []CameraControl{
		{"offset", "Offset (px)", -16, 16, 2, "Shifts red and blue in opposite directions by this many pixels at the corners. Negative values reverse the shift. The center stays aligned."},
	}, 6},
	{CameraGraph, "Camera Effect", "A saved Material Studio graph. Mix blends the graph output with its input.", []CameraControl{
		{"mix", "Mix", 0, 1, 1, "Blends the saved graph output with the incoming image. Zero keeps the input and 1 uses only the graph output."},
	}, 7},
	{"grade", "Color grade", "Adjust exposure, contrast, saturation and warmth at this point in the stack.", []CameraControl{
		{"exposure", "Exposure", -4, 4, 0, "Brightness in stops. Zero preserves incoming brightness."},
		{"contrast", "Contrast", 0, 3, 1, "Contrast around middle gray. One preserves contrast."},
		{"saturation", "Saturation", 0, 2, 1.1, "Zero produces grayscale. One preserves saturation."},
		{"warmth", "Warmth", -1, 1, 0, "Shift toward amber or blue."},
	}, 8},
	{"bloom", "Soft bloom", "Spread bright display colors onto neighboring pixels.", []CameraControl{
		{"amount", "Strength", 0, 2, .4, "Gain for the soft glow. Zero leaves the input unchanged."},
		{"threshold", "Threshold", 0, 1, .7, "Only values above this brightness contribute."},
		{"radius", "Radius (px)", 1, 32, 5, "Sample distance in screen pixels."},
	}, 9},
	{"vignette", "Vignette", "Darken the edges of the frame.", []CameraControl{
		{"amount", "Strength", 0, 1, .5, "Darkening at the frame corners."},
		{"radius", "Clear radius", 0, .99, .35, "Distance from the center to the start of the fade, relative to a corner."},
	}, 10},
	{"transition", "Transition", "Fade or wipe to black or white. Animate Progress from 0 to 1.", []CameraControl{
		{"progress", "Progress", 0, 1, 0, "Zero shows the scene and one shows the target shade."},
		{"shade", "Shade", 0, 1, 0, "Target gray level from black to white."},
		{"wipe", "Wipe", 0, 1, 0, "Zero fades uniformly. One wipes across the frame."},
		{"angle", "Angle (°)", -180, 180, 0, "Wipe direction in degrees. Zero moves to the right."},
	}, 11},
}

// CameraEffects returns the read-only authoring catalog.
func CameraEffects() []CameraEffect { return cameraEffects }

func (p CameraPass) Definition() (CameraEffect, bool) {
	for _, e := range cameraEffects {
		if e.Key == p.Effect {
			return e, true
		}
	}
	return CameraEffect{}, false
}

func NewCameraPass(id, effect string) (CameraPass, error) {
	p := CameraPass{ID: id, Effect: effect}
	e, ok := p.Definition()
	if !ok {
		return CameraPass{}, fmt.Errorf("unknown camera effect %q", effect)
	}
	for i, c := range e.Controls {
		p.Values[i] = c.Default
	}
	return p, nil
}

func (s CameraStack) Len() int {
	for i, p := range s {
		if p.Effect == "" {
			return i
		}
	}
	return len(s)
}

func (s CameraStack) Validate() error {
	for i, p := range s {
		if p == (CameraPass{}) {
			continue
		}
		if i > 0 && s[i-1].Effect == "" {
			return fmt.Errorf("camera pass %d follows an empty slot", i+1)
		}
		if strings.TrimSpace(p.ID) == "" || len(p.ID) > 64 {
			return fmt.Errorf("camera pass %d needs an id of 1 to 64 bytes", i+1)
		}
		for _, prev := range s[:i] {
			if prev.ID == p.ID {
				return fmt.Errorf("duplicate camera pass id %q", p.ID)
			}
		}
		if p.Effect == CameraGraph {
			if (p.Preview == nil && !cameraAssetID.MatchString(p.Asset)) || (p.Preview != nil && p.Asset != "") {
				return fmt.Errorf("camera pass %q needs a saved Camera Effect material ID", p.ID)
			}
		} else if p.Asset != "" || p.Preview != nil {
			return fmt.Errorf("camera pass %q does not accept an asset", p.ID)
		}
		e, ok := p.Definition()
		if !ok {
			return fmt.Errorf("unknown camera effect %q", p.Effect)
		}
		for j, c := range e.Controls {
			if x := p.Values[j]; !(x >= c.Min && x <= c.Max) {
				return fmt.Errorf("camera pass %q %s must be %g..%g", p.ID, c.Key, c.Min, c.Max)
			}
		}
	}
	return nil
}

// Named parameters allow controls to be added without reinterpreting saved data.
type cameraPassJSON struct {
	Asset    string                   `json:"asset,omitempty"`
	ID       string                   `json:"id"`
	Effect   string                   `json:"effect"`
	Disabled bool                     `json:"disabled"`
	Params   map[string]*matrix.Float `json:"params"`
}

func (s CameraStack) MarshalJSON() ([]byte, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	list := make([]cameraPassJSON, s.Len())
	for i := range list {
		p := &s[i]
		e, _ := p.Definition()
		if p.Preview != nil {
			return nil, fmt.Errorf("save the Camera Effect before binding it")
		}
		item := cameraPassJSON{p.Asset, p.ID, p.Effect, p.Disabled, make(map[string]*matrix.Float)}
		for j, c := range e.Controls {
			item.Params[c.Key] = &p.Values[j]
		}
		list[i] = item
	}
	return json.Marshal(list)
}

func (s *CameraStack) UnmarshalJSON(raw []byte) error {
	var list []cameraPassJSON
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&list); err != nil {
		return err
	}
	if list == nil || len(list) > MaxCameraPasses {
		return fmt.Errorf("post.passes expects a list of up to %d camera passes", MaxCameraPasses)
	}
	var next CameraStack
	for i, item := range list {
		p, err := NewCameraPass(item.ID, item.Effect)
		if err != nil {
			return err
		}
		p.Disabled = item.Disabled
		p.Asset = item.Asset
		e, _ := p.Definition()
		for j, c := range e.Controls {
			if v := item.Params[c.Key]; v != nil {
				p.Values[j] = *v
				delete(item.Params, c.Key)
			}
		}
		for key := range item.Params {
			return fmt.Errorf("invalid %s parameter %q", item.Effect, key)
		}
		next[i] = p
	}
	if err := next.Validate(); err != nil {
		return err
	}
	*s = next
	return nil
}
