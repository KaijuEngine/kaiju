// Package display resolves project display settings without depending on a window or GPU.
package display

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
)

const AssetKey = ".game-display"

type Size struct{ Width, Height int }

func (s Size) Valid() bool {
	return s.Width > 0 && s.Height > 0 && s.Width <= 65535 && s.Height <= 65535
}

func (s Size) Contains(t Size) bool { return t.Valid() && t.Width <= s.Width && t.Height <= s.Height }
func (s Size) Matches(t Size) bool {
	return s.Valid() && t.Valid() && int64(s.Width)*int64(t.Height) == int64(t.Width)*int64(s.Height)
}

func (s Size) String() string { return fmt.Sprintf("%dx%d", s.Width, s.Height) }

func parse(raw, sep string) (Size, error) {
	a, b, _ := strings.Cut(strings.ToLower(strings.TrimSpace(raw)), sep)
	x, _ := strconv.Atoi(strings.TrimSpace(a))
	y, _ := strconv.Atoi(strings.TrimSpace(b))
	s := Size{x, y}
	if !s.Valid() {
		return Size{}, fmt.Errorf("invalid dimensions %q (expected width%sheight)", raw, sep)
	}
	return s, nil
}

// Settings keeps text fields comparable and independently editable by the settings inspector.
type Settings struct {
	AndroidRenderPercent int `json:",omitempty"`
	Aspect               string
	Locked               bool
	Startup              string
	Restricted           bool
	Resolutions          string
}

type Config struct {
	AndroidRenderPercent int
	Aspect, Startup      Size
	Locked, Restricted   bool
	Sizes                []Size
}

func (s Settings) Parse() (Config, error) {
	var c Config
	var err error
	if n := s.AndroidRenderPercent; n != 0 && (n < 25 || n > 100) {
		return c, errors.New("Android render percent must be 0 (native) or 25 through 100")
	}
	c.AndroidRenderPercent = s.AndroidRenderPercent
	c.Locked, c.Restricted = s.Locked, s.Restricted
	if s.Aspect != "" {
		if c.Aspect, err = parse(s.Aspect, ":"); err != nil {
			return c, err
		}
	}
	if c.Locked && !c.Aspect.Valid() {
		return c, errors.New("aspect lock requires a PC aspect ratio")
	}
	if s.Resolutions != "" {
		for raw := range strings.SplitSeq(s.Resolutions, ",") {
			size, err := parse(raw, "x")
			if err != nil {
				return c, err
			}
			if !c.Compatible(size) {
				return c, fmt.Errorf("%s does not match the locked aspect ratio", size)
			}
			if !slices.Contains(c.Sizes, size) {
				c.Sizes = append(c.Sizes, size)
			}
		}
	}
	if c.Restricted && len(c.Sizes) == 0 {
		return c, errors.New("restricted resizing requires at least one resolution")
	}
	if s.Startup != "" {
		if c.Startup, err = parse(s.Startup, "x"); err != nil {
			return c, err
		}
		if !c.Allows(c.Startup) {
			return c, fmt.Errorf("startup size %s conflicts with the aspect lock or resolution list", c.Startup)
		}
	}
	return c, nil
}

func (c Config) Compatible(s Size) bool { return s.Valid() && (!c.Locked || c.Aspect.Matches(s)) }
func (c Config) Allows(s Size) bool {
	return c.Compatible(s) && (!c.Restricted || slices.Contains(c.Sizes, s))
}

func rounded(x, y, d int) int { return max(1, int((int64(x)*int64(y)+int64(d)/2)/int64(d))) }

// Fit preserves proportions to the nearest pixel, without exceeding the bounds.
func Fit(bounds, ratio Size) Size {
	if !bounds.Valid() || !ratio.Valid() {
		return bounds
	}
	if int64(bounds.Width)*int64(ratio.Height) > int64(bounds.Height)*int64(ratio.Width) {
		return Size{rounded(bounds.Height, ratio.Width, ratio.Height), bounds.Height}
	}
	return Size{bounds.Width, rounded(bounds.Width, ratio.Height, ratio.Width)}
}

func (c Config) Area(client Size) image.Rectangle {
	size := client
	if c.Locked {
		size = Fit(client, c.Aspect)
	}
	x, y := (client.Width-size.Width)/2, (client.Height-size.Height)/2
	return image.Rect(x, y, x+size.Width, y+size.Height)
}

func (c Config) Launch(work, code, defaults Size) Size {
	requested := c.Startup
	if !requested.Valid() && c.Aspect.Valid() {
		requested = Fit(Size{work.Width * 4 / 5, work.Height * 4 / 5}, c.Aspect)
	} else if !requested.Valid() {
		requested = defaults
	}
	if code.Width > 0 {
		requested.Width = code.Width
	}
	if code.Height > 0 {
		requested.Height = code.Height
	}
	if c.Locked && !c.Aspect.Matches(requested) {
		if code.Width > 0 && code.Height <= 0 {
			requested.Height = rounded(code.Width, c.Aspect.Height, c.Aspect.Width)
		} else if code.Height > 0 && code.Width <= 0 {
			requested.Width = rounded(code.Height, c.Aspect.Width, c.Aspect.Height)
		} else {
			requested = Fit(requested, c.Aspect)
		}
	}
	if work.Contains(requested) && (!c.Restricted || slices.Contains(c.Sizes, requested)) {
		return requested
	}
	var best Size
	for _, s := range c.Sizes {
		if work.Contains(s) && (!work.Contains(requested) || requested.Contains(s)) && int64(s.Width)*int64(s.Height) > int64(best.Width)*int64(best.Height) {
			best = s
		}
	}
	if best.Valid() {
		return best
	}
	if c.Restricted {
		for _, s := range c.Sizes {
			if work.Contains(s) && (!best.Valid() || s.Width < best.Width) {
				best = s
			}
		}
		if best.Valid() {
			return best
		}
	}
	if work.Contains(requested) {
		return requested
	}
	return Fit(work, requested)
}

type Preset struct {
	Name  string
	Ratio Size
}

func Presets(raw string) ([]Preset, error) {
	var out []Preset
	if strings.TrimSpace(raw) == "" {
		return out, nil
	}
	for item := range strings.SplitSeq(raw, ",") {
		name, value, named := strings.Cut(strings.TrimSpace(item), "=")
		if !named {
			value = name
		}
		name = strings.TrimSpace(name)
		if name == "" || slices.ContainsFunc(out, func(p Preset) bool { return strings.EqualFold(p.Name, name) }) {
			return nil, fmt.Errorf("empty or duplicate preview name %q", name)
		}
		r, err := parse(value, ":")
		if err != nil {
			return nil, err
		}
		out = append(out, Preset{name, r})
	}
	return out, nil
}

// Preview preserves the tool's long edge when switching orientation.
func Preview(r Size, w, h int) (int, int) {
	if !r.Valid() {
		return w, h
	}
	edge := max(w, h)
	s := Fit(Size{edge, edge}, r)
	return s.Width, s.Height
}

func (s Settings) DefaultRatio() Size {
	c, err := s.Parse()
	if err != nil {
		return Size{}
	}
	if c.Startup.Valid() {
		return c.Startup
	}
	return c.Aspect
}
