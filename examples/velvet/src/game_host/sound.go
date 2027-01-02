package game_host

import (
	"kaijuengine.com/engine"
	stageaudio "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	"kaijuengine.com/platform/audio"
)

type sound struct {
	a       *audio.Audio
	muted   bool
	sources []*engine.Entity
}

func (s *sound) init(h *engine.Host, entities []*engine.Entity) {
	s.a = h.Audio()
	s.muted = s.a == nil
	s.sources = entities
}
func (s *sound) play(name string) {
	if !s.muted {
		for _, e := range s.sources {
			stageaudio.Trigger(e, name)
		}
	}
}
func (s *sound) toggle() {
	if s.a == nil {
		return
	}
	s.muted = !s.muted
	if s.muted {
		s.a.MuteMusic()
		s.a.MuteSounds()
	} else {
		s.a.UnmuteMusic()
		s.a.UnmuteSounds()
	}
}
