// Copyright (c) 2015-present Brent Farris. MIT License.
package lighting

import "fmt"

// ProbeQuality changes tracing effort only. Keep the artist's layout and
// memory budget identical when comparing results at different quality levels.
type ProbeQuality struct {
	Name    string `json:"name"`
	Samples int    `json:"samples"`
	Bounces int    `json:"bounces"`
}

func ProbeQualities() []ProbeQuality {
	return []ProbeQuality{{"draft", 16, 1}, {"medium", 64, 2}, {"high", 128, 3}, {"production", 256, 4}}
}

func (s *BakedGI) SetQuality(name string) error {
	for _, q := range ProbeQualities() {
		if q.Name == name {
			s.Samples, s.Bounces = q.Samples, q.Bounces
			return nil
		}
	}
	return fmt.Errorf("unknown bakedGI quality %q, use draft, medium, high or production", name)
}

func (s BakedGI) Quality() string {
	s = s.Defaults("")
	for _, q := range ProbeQualities() {
		if s.Samples == q.Samples && s.Bounces == q.Bounces {
			return q.Name
		}
	}
	return "custom"
}
