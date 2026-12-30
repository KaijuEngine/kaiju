/******************************************************************************/
/* sprite_meta.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package textures

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	DefaultPixelsPerUnit float32 = 100
	ProjectPPUKey                = ".pixels-per-unit"
	DefaultAnimationFPS  float32 = 12
)

// NineSlice defines 9-slice border insets in source image pixels.
// Center fill is enabled by default unless OmitCenter is true.
type NineSlice struct {
	Left       int    `json:"left,omitempty"`
	Top        int    `json:"top,omitempty"`
	Right      int    `json:"right,omitempty"`
	Bottom     int    `json:"bottom,omitempty"`
	OmitCenter bool   `json:"omitCenter,omitempty"`
	Repeat     string `json:"repeat,omitempty"` // "", "stretch", "repeat", "round", "space"
	// DisplayScale scales UI background corners only. Zero (absent) means 1:1.
	DisplayScale float32 `json:"displayScale,omitempty"`
	// PreserveTransparency skips the solid fill beneath a multiply-tinted UI background.
	PreserveTransparency bool `json:"preserveTransparency,omitempty"`
}

func (n NineSlice) EffectiveDisplayScale() float32 {
	if n.DisplayScale == 0 {
		return 1
	}
	return n.DisplayScale
}

func (n *NineSlice) HasBorders() bool {
	return n != nil && (n.Left > 0 || n.Top > 0 || n.Right > 0 || n.Bottom > 0)
}

func (n *NineSlice) Validate() error {
	if n == nil {
		return nil
	}
	if n.Left < 0 || n.Top < 0 || n.Right < 0 || n.Bottom < 0 {
		return errors.New("nine-slice borders must be non-negative")
	}
	if n.DisplayScale < 0 || math.IsNaN(float64(n.DisplayScale)) || math.IsInf(float64(n.DisplayScale), 0) {
		return errors.New("nine-slice display scale must be finite and non-negative")
	}
	switch n.Repeat {
	case "", "stretch", "repeat", "round", "space":
	default:
		return fmt.Errorf("invalid nine-slice repeat mode %q", n.Repeat)
	}
	return nil
}

// BorderImageSliceCSS formats the nine-slice inset values for CSS border-image-slice
// in top/right/bottom/left order.
func (n *NineSlice) BorderImageSliceCSS() string {
	if !n.HasBorders() {
		return "25% fill"
	}
	parts := []string{
		strconv.Itoa(n.Top),
		strconv.Itoa(n.Right),
		strconv.Itoa(n.Bottom),
		strconv.Itoa(n.Left),
	}
	if !n.OmitCenter {
		parts = append(parts, "fill")
	}
	return strings.Join(parts, " ")
}

func (n *NineSlice) Clone() *NineSlice {
	if n == nil {
		return nil
	}
	cp := *n
	return &cp
}

// SpriteRect defines a single sprite sub-rectangle inside a texture atlas in
// top-left image pixel coordinates.
type SpriteRect struct {
	Key       string      `json:"key"`
	Name      string      `json:"name"`
	X         int         `json:"x"`
	Y         int         `json:"y"`
	Width     int         `json:"width"`
	Height    int         `json:"height"`
	Pivot     *[2]float32 `json:"pivot,omitempty"`
	NineSlice *NineSlice  `json:"nineSlice,omitempty"`
}

func (s SpriteRect) EffectivePivot() [2]float32 {
	if s.Pivot != nil {
		return *s.Pivot
	}
	return [2]float32{0.5, 0.5}
}

// ShaderUVs returns the Kaiju shader instance UV vector (u, v, uw, vh) expected
// by writeTexCoords() in kaiju.glsl and ui.vert.
func (s SpriteRect) ShaderUVs(texW, texH int) [4]float32 {
	if texW <= 0 || texH <= 0 || s.Width <= 0 || s.Height <= 0 {
		return [4]float32{0, 0, 1, 1}
	}
	w := float32(texW)
	h := float32(texH)
	u := float32(s.X) / w
	uw := float32(s.Width) / w
	vh := float32(s.Height) / h
	v := 1.0 - float32(s.Y)/h - vh
	return [4]float32{u, v, uw, vh}
}

// UVBounds returns direct top-left UV0 bounds (u0, v0, u1, v1) where (0,0) is
// top-left and (1,1) is bottom-right of the texture.
func (s SpriteRect) UVBounds(texW, texH int) (u0, v0, u1, v1 float32) {
	if texW <= 0 || texH <= 0 || s.Width <= 0 || s.Height <= 0 {
		return 0, 0, 1, 1
	}
	w := float32(texW)
	h := float32(texH)
	return float32(s.X) / w, float32(s.Y) / h, float32(s.X+s.Width) / w, float32(s.Y+s.Height) / h
}

func (s SpriteRect) Clone() SpriteRect {
	out := s
	if s.Pivot != nil {
		p := *s.Pivot
		out.Pivot = &p
	}
	out.NineSlice = s.NineSlice.Clone()
	return out
}

// SpriteAnimationFrame references a sprite key within the same texture and an
// optional hold multiplier (defaults to 1).
type SpriteAnimationFrame struct {
	SpriteKey string `json:"spriteKey"`
	Hold      int    `json:"hold,omitempty"`
}

func (f SpriteAnimationFrame) EffectiveHold() int {
	if f.Hold <= 0 {
		return 1
	}
	return f.Hold
}

// SpriteAnimation defines a named frame sequence built from sprites in the texture.
type SpriteAnimation struct {
	Name   string                 `json:"name"`
	FPS    float32                `json:"fps,omitempty"`
	Loop   string                 `json:"loop,omitempty"` // "", "loop", "once", "pingpong"
	Frames []SpriteAnimationFrame `json:"frames,omitempty"`
}

func (a SpriteAnimation) EffectiveFPS() float32 {
	if a.FPS <= 0 {
		return DefaultAnimationFPS
	}
	return a.FPS
}

func (a SpriteAnimation) EffectiveLoop() string {
	if a.Loop == "" {
		return "loop"
	}
	return a.Loop
}

func (a SpriteAnimation) Clone() SpriteAnimation {
	out := a
	if len(a.Frames) > 0 {
		out.Frames = append([]SpriteAnimationFrame(nil), a.Frames...)
	}
	return out
}

// FrameIndexAt evaluates which frame index should be displayed at elapsed time t (seconds).
func (a SpriteAnimation) FrameIndexAt(elapsed float64) int {
	n := len(a.Frames)
	if n == 0 {
		return -1
	}
	if n == 1 {
		return 0
	}
	fps := float64(a.EffectiveFPS())
	if fps <= 0 || math.IsNaN(elapsed) || elapsed < 0 {
		return 0
	}
	// Build expanded tick sequence respecting Hold multipliers.
	totalTicks := 0
	for i := range a.Frames {
		totalTicks += a.Frames[i].EffectiveHold()
	}
	if totalTicks <= 0 {
		return 0
	}
	tick := int(math.Floor(elapsed * fps))
	switch a.EffectiveLoop() {
	case "once":
		if tick >= totalTicks {
			return n - 1
		}
	case "pingpong":
		if totalTicks > 1 {
			cycle := (totalTicks - 1) * 2
			tick = tick % cycle
			if tick >= totalTicks {
				tick = cycle - tick
			}
		} else {
			tick = 0
		}
	default: // "loop"
		tick = tick % totalTicks
	}
	acc := 0
	for i := range a.Frames {
		acc += a.Frames[i].EffectiveHold()
		if tick < acc {
			return i
		}
	}
	return n - 1
}

// TextureMeta holds sprite slicing, animation clips, and nine-slice metadata
// stored in ContentConfig.Texture (.kaiju.json) and bridged to runtime builds.
type TextureMeta struct {
	IsSprite      bool              `json:"isSprite,omitempty"`
	PixelsPerUnit float32           `json:"pixelsPerUnit,omitempty"`
	NineSlice     *NineSlice        `json:"nineSlice,omitempty"`
	Sprites       []SpriteRect      `json:"sprites,omitempty"`
	Animations    []SpriteAnimation `json:"animations,omitempty"`
}

func (m *TextureMeta) IsEmpty() bool {
	if m == nil {
		return true
	}
	return !m.IsSprite && m.PixelsPerUnit <= 0 && !m.NineSlice.HasBorders() && len(m.Sprites) == 0 && len(m.Animations) == 0
}

func (m *TextureMeta) EffectivePPU() float32 {
	return m.ResolvePPU(DefaultPixelsPerUnit)
}

// ResolvePPU preserves explicit overrides even when equal to the current default.
func (m *TextureMeta) ResolvePPU(project float32) float32 {
	if m == nil || !ValidPPU(m.PixelsPerUnit) {
		if ValidPPU(project) {
			return project
		}
		return DefaultPixelsPerUnit
	}
	return m.PixelsPerUnit
}

func (m *TextureMeta) SpriteByKey(key string) (SpriteRect, bool) {
	if m == nil || key == "" {
		return SpriteRect{}, false
	}
	for i := range m.Sprites {
		if m.Sprites[i].Key == key {
			return m.Sprites[i], true
		}
	}
	return SpriteRect{}, false
}

func (m *TextureMeta) AnimationByName(name string) (SpriteAnimation, bool) {
	if m == nil || name == "" {
		return SpriteAnimation{}, false
	}
	for i := range m.Animations {
		if m.Animations[i].Name == name {
			return m.Animations[i], true
		}
	}
	return SpriteAnimation{}, false
}

// EffectiveNineSlice returns the sprite-level nine-slice if present, otherwise
// the root texture nine-slice if configured.
func (m *TextureMeta) EffectiveNineSlice(spriteKey string) *NineSlice {
	if m == nil {
		return nil
	}
	if spriteKey != "" {
		if sp, ok := m.SpriteByKey(spriteKey); ok && sp.NineSlice.HasBorders() {
			return sp.NineSlice
		}
	}
	if m.NineSlice.HasBorders() {
		return m.NineSlice
	}
	return nil
}

func (m *TextureMeta) Clone() *TextureMeta {
	if m == nil {
		return nil
	}
	out := &TextureMeta{
		IsSprite:      m.IsSprite,
		PixelsPerUnit: m.PixelsPerUnit,
		NineSlice:     m.NineSlice.Clone(),
	}
	if len(m.Sprites) > 0 {
		out.Sprites = make([]SpriteRect, len(m.Sprites))
		for i := range m.Sprites {
			out.Sprites[i] = m.Sprites[i].Clone()
		}
	}
	if len(m.Animations) > 0 {
		out.Animations = make([]SpriteAnimation, len(m.Animations))
		for i := range m.Animations {
			out.Animations[i] = m.Animations[i].Clone()
		}
	}
	return out
}

func (m *TextureMeta) Validate() error {
	if m == nil {
		return nil
	}
	if m.PixelsPerUnit != 0 && !ValidPPU(m.PixelsPerUnit) {
		return errors.New("pixelsPerUnit must be non-negative")
	}
	if err := m.NineSlice.Validate(); err != nil {
		return err
	}
	keys := make(map[string]struct{}, len(m.Sprites))
	for i := range m.Sprites {
		sp := &m.Sprites[i]
		if strings.TrimSpace(sp.Key) == "" {
			return fmt.Errorf("sprite %d has empty key", i)
		}
		if _, dup := keys[sp.Key]; dup {
			return fmt.Errorf("duplicate sprite key %q", sp.Key)
		}
		keys[sp.Key] = struct{}{}
		if sp.X < 0 || sp.Y < 0 || sp.Width <= 0 || sp.Height <= 0 {
			return fmt.Errorf("sprite %q has invalid bounds (%d,%d %dx%d)", sp.Key, sp.X, sp.Y, sp.Width, sp.Height)
		}
		if err := sp.NineSlice.Validate(); err != nil {
			return fmt.Errorf("sprite %q: %w", sp.Key, err)
		}
	}
	animNames := make(map[string]struct{}, len(m.Animations))
	for i := range m.Animations {
		a := &m.Animations[i]
		if strings.TrimSpace(a.Name) == "" {
			return fmt.Errorf("animation %d has empty name", i)
		}
		if _, dup := animNames[a.Name]; dup {
			return fmt.Errorf("duplicate animation name %q", a.Name)
		}
		animNames[a.Name] = struct{}{}
		if a.FPS < 0 {
			return fmt.Errorf("animation %q has negative fps", a.Name)
		}
		switch a.Loop {
		case "", "loop", "once", "pingpong":
		default:
			return fmt.Errorf("animation %q has invalid loop mode %q", a.Name, a.Loop)
		}
		for j, f := range a.Frames {
			if _, ok := keys[f.SpriteKey]; !ok {
				return fmt.Errorf("animation %q frame %d references unknown sprite %q", a.Name, j, f.SpriteKey)
			}
		}
	}
	return nil
}

func (m *TextureMeta) MarshalCompact() (string, error) {
	if m.IsEmpty() {
		return "", nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func ParseTextureMeta(raw string) (*TextureMeta, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var m TextureMeta
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func ValidPPU(v float32) bool { return v > 0 && !math.IsInf(float64(v), 0) }

// SpriteSize resolves each authored axis independently.
func SpriteSize(w, h float32, px, py int, ppu float32) (float32, float32) {
	if w <= 0 {
		w = float32(px) / ppu
	}
	if h <= 0 {
		h = float32(py) / ppu
	}
	return w, h
}
