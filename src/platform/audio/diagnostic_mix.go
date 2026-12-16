package audio

// DiagnosticMix is a temporary attenuation layered over the game's settings.
// All values are linear. Unity leaves the mix unchanged.
type DiagnosticMix struct {
	Master float32 `json:"master"`
	Music  float32 `json:"music"`
	Sound  float32 `json:"sound"`
}

func (a *Audio) DiagnosticMix() DiagnosticMix {
	if a.mix == nil {
		return DiagnosticMix{1, 1, 1}
	}
	return *a.mix
}

// SetDiagnosticMix updates live and future voices without changing the
// settings that gameplay sees, including the levels restored after unmuting.
func (a *Audio) SetDiagnosticMix(m DiagnosticMix) bool {
	if !(m.Master >= 0 && m.Master <= 1 && m.Music >= 0 && m.Music <= 1 && m.Sound >= 0 && m.Sound <= 1) {
		return false
	}
	if m == a.DiagnosticMix() {
		return true
	}
	if m == (DiagnosticMix{1, 1, 1}) {
		a.mix = nil
	} else {
		a.mix = &m
	}
	a.SetMusicVolume(a.bgmVolume)
	a.SetSoundVolume(a.sfxVolume)
	return true
}

// BusGain includes diagnostic attenuation but precedes per-source gain and spatialization.
func (a *Audio) BusGain(sound bool) float32 {
	m := a.DiagnosticMix()
	if sound {
		return a.sfxVolume * m.Master * m.Sound
	}
	return a.bgmVolume * m.Master * m.Music
}

// ActiveVoices counts live handles from all playback paths, including
// direct mixer calls that have no Stage source.
func (a *Audio) ActiveVoices() (music, sound int) {
	for h := range a.musicGains {
		if a.IsValidVoiceHandle(h) {
			music++
		}
	}
	for h := range a.soundGains {
		if a.IsValidVoiceHandle(h) {
			sound++
		}
	}
	return
}
