package visual2d

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"kaijuengine.com/matrix"
)

// FrameClip references regions by stable ID. Hold counts ticks at FPS.
// A positive Duration in milliseconds overrides the tick count.
type FrameClip struct {
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	FPS      matrix.Float `json:"fps"`
	Loop     bool         `json:"loop"`
	PingPong bool         `json:"pingPong,omitempty"`
	Repeat   int          `json:"repeat,omitempty"` // cycle limit for a loop, zero means forever
	Frames   []ClipFrame  `json:"frames"`
}

type ClipFrame struct {
	Region      string       `json:"region"`
	Hold        int          `json:"hold,omitempty"`
	Duration    int          `json:"duration,omitempty"`
	Event       string       `json:"event,omitempty"`
	Attachments []Attachment `json:"attachments,omitempty"`
}

// Position is measured in untrimmed region pixels from the top left.
type Attachment struct {
	Name     string      `json:"name"`
	Position matrix.Vec2 `json:"position"`
}

func (c FrameClip) Clone() FrameClip {
	c.Frames = slices.Clone(c.Frames)
	for i := range c.Frames {
		c.Frames[i].Attachments = slices.Clone(c.Frames[i].Attachments)
	}
	return c
}

func (d SpriteDocument) Clip(id string) (FrameClip, bool) {
	for _, clip := range d.Clips {
		if clip.ID == id {
			return clip, true
		}
	}
	return FrameClip{}, false
}

func validateClips(clips []FrameClip, regions map[string]bool) error {
	if len(clips) == 0 {
		return nil
	}
	validText := func(s string) bool {
		return utf8.ValidString(s) && strings.TrimSpace(s) != "" && !strings.ContainsAny(s, "\x00\r\n")
	}
	keys, names := map[string]bool{}, map[string]bool{}
	count := 0
	for _, c := range clips {
		name := strings.ToLower(strings.TrimSpace(c.Name))
		if !ValidID(c.ID) || keys[c.ID] || !validText(c.Name) || names[name] {
			return fmt.Errorf("invalid or duplicate sprite clip %q", c.Name)
		}
		keys[c.ID], names[name] = true, true
		count += len(c.Frames)
		if !finite(c.FPS) || c.FPS < .001 || c.FPS > 1000 || c.Repeat < 0 || c.Repeat > 1000000 || len(c.Frames) == 0 || count > MaxSpriteRegions {
			return fmt.Errorf("invalid frame count, FPS or repeat count in %q", c.Name)
		}
		for i, f := range c.Frames {
			if !regions[f.Region] {
				return fmt.Errorf("clip %q frame %d references unknown region %q", c.Name, i+1, f.Region)
			}
			if f.Hold < 0 || f.Hold > 1000000 || f.Duration < 0 || f.Duration > 86400000 || f.Hold == 0 && f.Duration == 0 {
				return fmt.Errorf("clip %q frame %d needs a positive hold or duration", c.Name, i+1)
			}
			if f.Event != "" && !validText(f.Event) {
				return fmt.Errorf("invalid event in %q frame %d", c.Name, i+1)
			}
			points := map[string]bool{}
			for _, a := range f.Attachments {
				if !validText(a.Name) || points[a.Name] || !finite(a.Position[0]) || !finite(a.Position[1]) {
					return fmt.Errorf("invalid or duplicate attachment %q in %q frame %d", a.Name, c.Name, i+1)
				}
				points[a.Name] = true
			}
		}
	}
	return nil
}

// FrameSequence is shared by Sprite Studio, headless inspection and Play.
// Durations are in seconds, frame indices are zero based. The return path
// omits the endpoints so a looping ping-pong never holds either end twice.
type FrameSequence struct {
	clip     FrameClip
	order    []int
	start    []float64
	duration float64
}

func (d SpriteDocument) Sequence(id string) (*FrameSequence, error) {
	clip, ok := d.Clip(id)
	if !ok {
		return nil, fmt.Errorf("unknown sprite clip %q", id)
	}
	regions := make(map[string]bool, len(d.Regions))
	for _, r := range d.Regions {
		regions[r.ID] = true
	}
	if err := validateClips([]FrameClip{clip}, regions); err != nil {
		return nil, err
	}
	s := &FrameSequence{clip: clip.Clone()}
	appendFrame := func(i int) {
		f := clip.Frames[i]
		s.order = append(s.order, i)
		s.start = append(s.start, s.duration)
		if f.Duration > 0 {
			s.duration += float64(f.Duration) / 1000
		} else {
			s.duration += float64(f.Hold) / float64(clip.FPS)
		}
	}
	for i := range clip.Frames {
		appendFrame(i)
	}
	if clip.PingPong {
		for i := len(clip.Frames) - 2; i > 0; i-- {
			appendFrame(i)
		}
	}
	return s, nil
}

func (s *FrameSequence) Duration() float64            { return s.duration }
func (s *FrameSequence) FrameStart(index int) float64 { return s.start[index] }
func (s *FrameSequence) Frame(index int) ClipFrame    { return s.clip.Frames[index] }

func (s *FrameSequence) limit() int {
	if !s.clip.Loop {
		return 1
	}
	return s.clip.Repeat
}

func (s *FrameSequence) locate(seconds float64) (int, float64, bool) {
	if !(seconds >= 0) || matrix.IsInf(seconds, 0) {
		seconds = 0
	}
	// Absorb accumulation error at exact boundaries such as three 0.1s holds.
	seconds += 1e-10
	cycle := matrix.Floor(seconds / s.duration)
	if limit := s.limit(); limit > 0 && cycle >= float64(limit) {
		i := len(s.order) - 1
		if s.clip.PingPong {
			i = 0
		}
		return i, float64(limit), true
	}
	local := seconds - cycle*s.duration
	return max(0, sort.Search(len(s.start), func(i int) bool { return s.start[i] > local })-1), cycle, false
}

func (s *FrameSequence) Sample(seconds float64) (index int, finished bool) {
	i, _, finished := s.locate(seconds)
	return s.order[i], finished
}

// Events visits named frame entries in (from,to]. Use a negative from on
// initial playback to include frame zero. Seeking calls Sample directly.
func (s *FrameSequence) Events(from, to float64, emit func(int, ClipFrame)) error {
	if emit == nil || to < 0 || to <= from {
		return nil
	}
	i, cycle, done := s.locate(from)
	if done {
		return nil
	}
	if from >= 0 {
		i++
	}
	for n := 0; ; n++ {
		if i == len(s.order) {
			cycle++
			i = 0
			if limit := s.limit(); limit > 0 && cycle >= float64(limit) {
				return nil
			}
		}
		if cycle*s.duration+s.start[i] > to+1e-10 {
			return nil
		}
		if n >= MaxSpriteRegions {
			return errors.New("too many sprite frame entries in one simulation step")
		}
		index := s.order[i]
		if f := s.clip.Frames[index]; f.Event != "" {
			emit(index, f)
		}
		i++
	}
}
