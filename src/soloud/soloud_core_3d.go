package soloud

// This file corresponds to src/core/soloud_core_3d.cpp (SoLoud 20200207):
// 3d audio operations.
//
// The file-local vec3/mat3 helpers, the free functions doppler /
// attenuate*Distance and the MIN/MAX uses are ported 1:1 with float32 math.
// The C preprocessor macros MIN/MAX are written out inline (the classic
// `((a) < (b)) ? (a) : (b)` form has no double-evaluation hazard here).

import "math"

// vec3 mirrors the file-local struct vec3.
type vec3 struct {
	mX, mY, mZ float32
}

func (v *vec3) null() bool {
	if v.mX == 0 && v.mY == 0 && v.mZ == 0 {
		return true
	}
	return false
}

func (v *vec3) neg() {
	v.mX = -v.mX
	v.mY = -v.mY
	v.mZ = -v.mZ
}

func (v *vec3) mag() float32 {
	// C++: (float)sqrt(mX * mX + mY * mY + mZ * mZ)
	return float32(math.Sqrt(float64(v.mX*v.mX + v.mY*v.mY + v.mZ*v.mZ)))
}

func (v *vec3) normalize() {
	m := v.mag()
	if m == 0 {
		v.mX = 0
		v.mY = 0
		v.mZ = 0
		return
	}
	v.mX /= m
	v.mY /= m
	v.mZ /= m
}

func (v *vec3) dot(a *vec3) float32 {
	return v.mX*a.mX + v.mY*a.mY + v.mZ*a.mZ
}

func (v *vec3) sub(a *vec3) vec3 {
	var r vec3
	r.mX = v.mX - a.mX
	r.mY = v.mY - a.mY
	r.mZ = v.mZ - a.mZ
	return r
}

func (v *vec3) cross(a *vec3) vec3 {
	var r vec3

	r.mX = v.mY*a.mZ - a.mY*v.mZ
	r.mY = v.mZ*a.mX - a.mZ*v.mX
	r.mZ = v.mX*a.mY - a.mX*v.mY

	return r
}

// mat3 mirrors the file-local struct mat3.
type mat3 struct {
	m [3]vec3
}

func (m *mat3) mul(a *vec3) vec3 {
	var r vec3

	r.mX = m.m[0].mX*a.mX + m.m[0].mY*a.mY + m.m[0].mZ*a.mZ
	r.mY = m.m[1].mX*a.mX + m.m[1].mY*a.mY + m.m[1].mZ*a.mZ
	r.mZ = m.m[2].mX*a.mX + m.m[2].mY*a.mY + m.m[2].mZ*a.mZ

	return r
}

func (m *mat3) lookatRH(at *vec3, up vec3) {
	z := *at
	z.normalize()
	x := up.cross(&z)
	x.normalize()
	y := z.cross(&x)
	m.m[0] = x
	m.m[1] = y
	m.m[2] = z
}

func (m *mat3) lookatLH(at *vec3, up vec3) {
	z := *at
	z.normalize()
	x := up.cross(&z)
	x.normalize()
	y := z.cross(&x)
	x.neg() // flip x
	m.m[0] = x
	m.m[1] = y
	m.m[2] = z
}

// doppler mirrors the free function doppler(vec3 aDeltaPos, const vec3
// &aSrcVel, const vec3 &aDstVel, float aFactor, float aSoundSpeed).
func doppler(aDeltaPos vec3, aSrcVel *vec3, aDstVel *vec3, aFactor float32, aSoundSpeed float32) float32 {
	deltamag := aDeltaPos.mag()
	if deltamag == 0 {
		return 1.0
	}
	vls := aDeltaPos.dot(aDstVel) / deltamag
	vss := aDeltaPos.dot(aSrcVel) / deltamag
	maxspeed := aSoundSpeed / aFactor
	// MIN(vss, maxspeed); MIN(vls, maxspeed)
	if vss > maxspeed {
		vss = maxspeed
	}
	if vls > maxspeed {
		vls = maxspeed
	}
	return (aSoundSpeed - aFactor*vls) / (aSoundSpeed - aFactor*vss)
}

// attenuateInvDistance mirrors attenuateInvDistance.
func attenuateInvDistance(aDistance float32, aMinDistance float32, aMaxDistance float32, aRolloffFactor float32) float32 {
	distance := aDistance
	if !(distance > aMinDistance) { // MAX(aDistance, aMinDistance)
		distance = aMinDistance
	}
	if distance > aMaxDistance { // MIN(distance, aMaxDistance)
		distance = aMaxDistance
	}
	return aMinDistance / (aMinDistance + aRolloffFactor*(distance-aMinDistance))
}

// attenuateLinearDistance mirrors attenuateLinearDistance.
func attenuateLinearDistance(aDistance float32, aMinDistance float32, aMaxDistance float32, aRolloffFactor float32) float32 {
	distance := aDistance
	if !(distance > aMinDistance) { // MAX(aDistance, aMinDistance)
		distance = aMinDistance
	}
	if distance > aMaxDistance { // MIN(distance, aMaxDistance)
		distance = aMaxDistance
	}
	return 1 - aRolloffFactor*(distance-aMinDistance)/(aMaxDistance-aMinDistance)
}

// attenuateExponentialDistance mirrors attenuateExponentialDistance.
func attenuateExponentialDistance(aDistance float32, aMinDistance float32, aMaxDistance float32, aRolloffFactor float32) float32 {
	distance := aDistance
	if !(distance > aMinDistance) { // MAX(aDistance, aMinDistance)
		distance = aMinDistance
	}
	if distance > aMaxDistance { // MIN(distance, aMaxDistance)
		distance = aMaxDistance
	}
	// C++: (float)pow(distance / aMinDistance, -aRolloffFactor) — the float
	// division happens first, then pow in double.
	return float32(math.Pow(float64(distance/aMinDistance), float64(-aRolloffFactor)))
}

// update3dVoices_internal mirrors Soloud::update3dVoices_internal(unsigned
// int *aVoiceArray, unsigned int aVoiceCount).
func (s *Soloud) update3dVoices_internal(aVoiceArray []uint, aVoiceCount uint) {
	var speaker [MAX_CHANNELS]vec3

	var i int
	for i = 0; i < int(s.mChannels); i++ {
		speaker[i].mX = s.m3dSpeakerPosition[3*i+0]
		speaker[i].mY = s.m3dSpeakerPosition[3*i+1]
		speaker[i].mZ = s.m3dSpeakerPosition[3*i+2]
		speaker[i].normalize()
	}
	for ; i < MAX_CHANNELS; i++ {
		speaker[i].mX = 0
		speaker[i].mY = 0
		speaker[i].mZ = 0
	}

	var lpos, lvel, at, up vec3
	at.mX = s.m3dAt[0]
	at.mY = s.m3dAt[1]
	at.mZ = s.m3dAt[2]
	up.mX = s.m3dUp[0]
	up.mY = s.m3dUp[1]
	up.mZ = s.m3dUp[2]
	lpos.mX = s.m3dPosition[0]
	lpos.mY = s.m3dPosition[1]
	lpos.mZ = s.m3dPosition[2]
	lvel.mX = s.m3dVelocity[0]
	lvel.mY = s.m3dVelocity[1]
	lvel.mZ = s.m3dVelocity[2]
	var m mat3
	if s.mFlags&LEFT_HANDED_3D != 0 {
		m.lookatLH(&at, up)
	} else {
		m.lookatRH(&at, up)
	}

	for i = 0; i < int(aVoiceCount); i++ {
		v := &s.m3dData[aVoiceArray[i]]

		vol := float32(1)

		// custom collider
		if v.mCollider != nil {
			vol *= v.mCollider.Collide(s, v, v.mColliderData)
		}

		var pos, vel vec3
		pos.mX = v.m3dPosition[0]
		pos.mY = v.m3dPosition[1]
		pos.mZ = v.m3dPosition[2]

		vel.mX = v.m3dVelocity[0]
		vel.mY = v.m3dVelocity[1]
		vel.mZ = v.m3dVelocity[2]

		if v.mFlags&LISTENER_RELATIVE == 0 {
			pos = pos.sub(&lpos)
		}

		dist := pos.mag()

		// attenuation

		if v.mAttenuator != nil {
			vol *= v.mAttenuator.Attenuate(dist, v.m3dMinDistance, v.m3dMaxDistance, v.m3dAttenuationRolloff)
		} else {
			switch v.m3dAttenuationModel {
			case INVERSE_DISTANCE:
				vol *= attenuateInvDistance(dist, v.m3dMinDistance, v.m3dMaxDistance, v.m3dAttenuationRolloff)
			case LINEAR_DISTANCE:
				vol *= attenuateLinearDistance(dist, v.m3dMinDistance, v.m3dMaxDistance, v.m3dAttenuationRolloff)
			case EXPONENTIAL_DISTANCE:
				vol *= attenuateExponentialDistance(dist, v.m3dMinDistance, v.m3dMaxDistance, v.m3dAttenuationRolloff)
			default:
				//case AudioSource::NO_ATTENUATION:
			}
		}

		// cone

		// (todo) vol *= conev;

		// doppler
		v.mDopplerValue = doppler(pos, &vel, &lvel, v.m3dDopplerFactor, s.m3dSoundSpeed)

		// panning
		pos = m.mul(&pos)
		pos.normalize()

		// Apply volume to channels based on speaker vectors
		var j int
		for j = 0; j < int(s.mChannels); j++ {
			speakervol := (speaker[j].dot(&pos) + 1) / 2
			if speaker[j].null() {
				speakervol = 1
			}
			// Different speaker "focus" calculations to try, if the default "bleeds" too much..
			//speakervol = (speakervol * speakervol + speakervol) / 2;
			//speakervol = speakervol * speakervol;
			v.mChannelVolume[j] = vol * speakervol
		}
		for ; j < MAX_CHANNELS; j++ {
			v.mChannelVolume[j] = 0
		}

		v.m3dVolume = vol
	}
}

// Update3dAudio mirrors Soloud::update3dAudio.
func (s *Soloud) Update3dAudio() {
	var voicecount uint
	var voices [VOICE_COUNT]uint

	// Step 1 - find voices that need 3d processing
	s.lockAudioMutex_internal()
	for i := 0; i < int(s.mHighestVoice); i++ {
		if s.mVoice[i] != nil && s.mVoice[i].mFlags&PROCESS_3D != 0 {
			voices[voicecount] = uint(i)
			voicecount++
			s.m3dData[i].mFlags = s.mVoice[i].mFlags
		}
	}
	s.unlockAudioMutex_internal()

	// Step 2 - do 3d processing

	s.update3dVoices_internal(voices[:], voicecount)

	// Step 3 - update SoLoud voices

	s.lockAudioMutex_internal()
	for i := 0; i < int(voicecount); i++ {
		v := &s.m3dData[voices[i]]
		vi := s.mVoice[voices[i]]
		if vi != nil {
			s.updateVoiceRelativePlaySpeed_internal(voices[i])
			s.updateVoiceVolume_internal(voices[i])
			for j := 0; j < MAX_CHANNELS; j++ {
				vi.mChannelVolume[j] = v.mChannelVolume[j]
			}

			if vi.mOverallVolume < 0.001 {
				// Inaudible.
				vi.mFlags |= INAUDIBLE

				if vi.mFlags&INAUDIBLE_KILL != 0 {
					s.stopVoice_internal(voices[i])
				}
			} else {
				vi.mFlags &^= INAUDIBLE
			}
		}
	}

	s.mActiveVoiceDirty = true
	s.unlockAudioMutex_internal()
}

// Play3d mirrors Soloud::play3d(AudioSource &aSound, float aPosX, float
// aPosY, float aPosZ, float aVelX = 0, float aVelY = 0, float aVelZ = 0,
// float aVolume = -1.0f, bool aPaused = 0, unsigned int aBus = 0). The C++
// default arguments must be passed explicitly.
func (s *Soloud) Play3d(aSound *AudioSource, aPosX float32, aPosY float32, aPosZ float32, aVelX float32, aVelY float32, aVelZ float32, aVolume float32, aPaused bool, aBus uint) Handle {
	h := s.Play(aSound, aVolume, 0, true, aBus)
	s.lockAudioMutex_internal()
	v := s.getVoiceFromHandle_internal(h)
	if v < 0 {
		s.unlockAudioMutex_internal()
		return h
	}
	s.m3dData[v].mHandle = h
	s.mVoice[v].mFlags |= PROCESS_3D
	s.Set3dSourceParameters(h, aPosX, aPosY, aPosZ, aVelX, aVelY, aVelZ)

	samples := 0
	if aSound.mFlags&DISTANCE_DELAY != 0 {
		var pos vec3
		pos.mX = aPosX
		pos.mY = aPosY
		pos.mZ = aPosZ
		// C++ tests AudioSource::LISTENER_RELATIVE (same value as the
		// instance flag) against the *voice* flags.
		if s.mVoice[v].mFlags&LISTENER_RELATIVE == 0 {
			pos.mX -= s.m3dPosition[0]
			pos.mY -= s.m3dPosition[1]
			pos.mZ -= s.m3dPosition[2]
		}
		dist := pos.mag()
		// C++: (int)floor((dist / m3dSoundSpeed) * mSamplerate) — the
		// float/float division and float*unsigned multiply happen in
		// float32 precision before the double floor.
		samples += int(math.Floor(float64((dist / s.m3dSoundSpeed) * float32(s.mSamplerate))))
	}

	// C++: update3dVoices_internal((unsigned int *)&v, 1) — a one-element
	// array holding the voice index.
	s.update3dVoices_internal([]uint{uint(v)}, 1)
	s.updateVoiceRelativePlaySpeed_internal(uint(v))
	for j := 0; j < MAX_CHANNELS; j++ {
		s.mVoice[v].mChannelVolume[j] = s.m3dData[v].mChannelVolume[j]
	}

	s.updateVoiceVolume_internal(uint(v))

	// Fix initial voice volume ramp up
	for i := 0; i < MAX_CHANNELS; i++ {
		s.mVoice[v].mCurrentChannelVolume[i] = s.mVoice[v].mChannelVolume[i] * s.mVoice[v].mOverallVolume
	}

	if s.mVoice[v].mOverallVolume < 0.01 {
		// Inaudible.
		s.mVoice[v].mFlags |= INAUDIBLE

		if s.mVoice[v].mFlags&INAUDIBLE_KILL != 0 {
			s.stopVoice_internal(uint(v))
		}
	} else {
		s.mVoice[v].mFlags &^= INAUDIBLE
	}
	s.mActiveVoiceDirty = true

	s.unlockAudioMutex_internal()
	s.SetDelaySamples(h, uint32(samples))
	s.SetPause(h, aPaused)
	return h
}

// Play3dClocked mirrors Soloud::play3dClocked(time aSoundTime, AudioSource
// &aSound, float aPosX, float aPosY, float aPosZ, float aVelX, float aVelY,
// float aVelZ, float aVolume = -1.0f, unsigned int aBus = 0). The C++
// default arguments must be passed explicitly.
func (s *Soloud) Play3dClocked(aSoundTime float64, aSound *AudioSource, aPosX float32, aPosY float32, aPosZ float32, aVelX float32, aVelY float32, aVelZ float32, aVolume float32, aBus uint) Handle {
	h := s.Play(aSound, aVolume, 0, true, aBus)
	s.lockAudioMutex_internal()
	v := s.getVoiceFromHandle_internal(h)
	if v < 0 {
		s.unlockAudioMutex_internal()
		return h
	}
	s.m3dData[v].mHandle = h
	s.mVoice[v].mFlags |= PROCESS_3D
	s.Set3dSourceParameters(h, aPosX, aPosY, aPosZ, aVelX, aVelY, aVelZ)
	lasttime := s.mLastClockedTime
	if lasttime == 0 {
		lasttime = aSoundTime
		s.mLastClockedTime = aSoundTime
	}
	var pos vec3
	pos.mX = aPosX
	pos.mY = aPosY
	pos.mZ = aPosZ
	s.unlockAudioMutex_internal()

	// C++: (int)floor((aSoundTime - lasttime) * mSamplerate) — double math.
	samples := int(math.Floor((aSoundTime - lasttime) * float64(s.mSamplerate)))
	// Make sure we don't delay too much (or overflow)
	if samples < 0 || samples > 2048 {
		samples = 0
	}

	if aSound.mFlags&DISTANCE_DELAY != 0 {
		dist := pos.mag()
		// float32 math before the double floor, as in play3d.
		samples += int(math.Floor(float64((dist / s.m3dSoundSpeed) * float32(s.mSamplerate))))
	}

	s.update3dVoices_internal([]uint{uint(v)}, 1)
	s.lockAudioMutex_internal()
	s.updateVoiceRelativePlaySpeed_internal(uint(v))
	for j := 0; j < MAX_CHANNELS; j++ {
		s.mVoice[v].mChannelVolume[j] = s.m3dData[v].mChannelVolume[j]
	}

	s.updateVoiceVolume_internal(uint(v))

	// Fix initial voice volume ramp up
	for i := 0; i < MAX_CHANNELS; i++ {
		s.mVoice[v].mCurrentChannelVolume[i] = s.mVoice[v].mChannelVolume[i] * s.mVoice[v].mOverallVolume
	}

	if s.mVoice[v].mOverallVolume < 0.01 {
		// Inaudible.
		s.mVoice[v].mFlags |= INAUDIBLE

		if s.mVoice[v].mFlags&INAUDIBLE_KILL != 0 {
			s.stopVoice_internal(uint(v))
		}
	} else {
		s.mVoice[v].mFlags &^= INAUDIBLE
	}
	s.mActiveVoiceDirty = true
	s.unlockAudioMutex_internal()

	s.SetDelaySamples(h, uint32(samples))
	s.SetPause(h, false)
	return h
}

// Set3dSoundSpeed mirrors Soloud::set3dSoundSpeed(float aSpeed).
func (s *Soloud) Set3dSoundSpeed(aSpeed float32) Result {
	if aSpeed <= 0 {
		return INVALID_PARAMETER
	}
	s.m3dSoundSpeed = aSpeed
	return SO_NO_ERROR
}

// Get3dSoundSpeed mirrors Soloud::get3dSoundSpeed().
func (s *Soloud) Get3dSoundSpeed() float32 {
	return s.m3dSoundSpeed
}

// Set3dListenerParameters mirrors Soloud::set3dListenerParameters.
func (s *Soloud) Set3dListenerParameters(aPosX float32, aPosY float32, aPosZ float32, aAtX float32, aAtY float32, aAtZ float32, aUpX float32, aUpY float32, aUpZ float32, aVelocityX float32, aVelocityY float32, aVelocityZ float32) {
	s.m3dPosition[0] = aPosX
	s.m3dPosition[1] = aPosY
	s.m3dPosition[2] = aPosZ
	s.m3dAt[0] = aAtX
	s.m3dAt[1] = aAtY
	s.m3dAt[2] = aAtZ
	s.m3dUp[0] = aUpX
	s.m3dUp[1] = aUpY
	s.m3dUp[2] = aUpZ
	s.m3dVelocity[0] = aVelocityX
	s.m3dVelocity[1] = aVelocityY
	s.m3dVelocity[2] = aVelocityZ
}

// Set3dListenerPosition mirrors Soloud::set3dListenerPosition.
func (s *Soloud) Set3dListenerPosition(aPosX float32, aPosY float32, aPosZ float32) {
	s.m3dPosition[0] = aPosX
	s.m3dPosition[1] = aPosY
	s.m3dPosition[2] = aPosZ
}

// Set3dListenerAt mirrors Soloud::set3dListenerAt.
func (s *Soloud) Set3dListenerAt(aAtX float32, aAtY float32, aAtZ float32) {
	s.m3dAt[0] = aAtX
	s.m3dAt[1] = aAtY
	s.m3dAt[2] = aAtZ
}

// Set3dListenerUp mirrors Soloud::set3dListenerUp.
func (s *Soloud) Set3dListenerUp(aUpX float32, aUpY float32, aUpZ float32) {
	s.m3dUp[0] = aUpX
	s.m3dUp[1] = aUpY
	s.m3dUp[2] = aUpZ
}

// Set3dListenerVelocity mirrors Soloud::set3dListenerVelocity.
func (s *Soloud) Set3dListenerVelocity(aVelocityX float32, aVelocityY float32, aVelocityZ float32) {
	s.m3dVelocity[0] = aVelocityX
	s.m3dVelocity[1] = aVelocityY
	s.m3dVelocity[2] = aVelocityZ
}

// Set3dSourceParameters mirrors Soloud::set3dSourceParameters. Uses the
// FOR_ALL_VOICES_PRE_3D/POST_3D macros, which (like the C++) do not lock.
func (s *Soloud) Set3dSourceParameters(aVoiceHandle Handle, aPosX float32, aPosY float32, aPosZ float32, aVelocityX float32, aVelocityY float32, aVelocityZ float32) {
	s.forAllVoices3d_internal(aVoiceHandle, func(ch int) {
		s.m3dData[ch].m3dPosition[0] = aPosX
		s.m3dData[ch].m3dPosition[1] = aPosY
		s.m3dData[ch].m3dPosition[2] = aPosZ
		s.m3dData[ch].m3dVelocity[0] = aVelocityX
		s.m3dData[ch].m3dVelocity[1] = aVelocityY
		s.m3dData[ch].m3dVelocity[2] = aVelocityZ
	})
}

// Set3dSourcePosition mirrors Soloud::set3dSourcePosition.
func (s *Soloud) Set3dSourcePosition(aVoiceHandle Handle, aPosX float32, aPosY float32, aPosZ float32) {
	s.forAllVoices3d_internal(aVoiceHandle, func(ch int) {
		s.m3dData[ch].m3dPosition[0] = aPosX
		s.m3dData[ch].m3dPosition[1] = aPosY
		s.m3dData[ch].m3dPosition[2] = aPosZ
	})
}

// Set3dSourceVelocity mirrors Soloud::set3dSourceVelocity.
func (s *Soloud) Set3dSourceVelocity(aVoiceHandle Handle, aVelocityX float32, aVelocityY float32, aVelocityZ float32) {
	s.forAllVoices3d_internal(aVoiceHandle, func(ch int) {
		s.m3dData[ch].m3dVelocity[0] = aVelocityX
		s.m3dData[ch].m3dVelocity[1] = aVelocityY
		s.m3dData[ch].m3dVelocity[2] = aVelocityZ
	})
}

// Set3dSourceMinMaxDistance mirrors Soloud::set3dSourceMinMaxDistance.
func (s *Soloud) Set3dSourceMinMaxDistance(aVoiceHandle Handle, aMinDistance float32, aMaxDistance float32) {
	s.forAllVoices3d_internal(aVoiceHandle, func(ch int) {
		s.m3dData[ch].m3dMinDistance = aMinDistance
		s.m3dData[ch].m3dMaxDistance = aMaxDistance
	})
}

// Set3dSourceAttenuation mirrors Soloud::set3dSourceAttenuation.
func (s *Soloud) Set3dSourceAttenuation(aVoiceHandle Handle, aAttenuationModel uint, aAttenuationRolloffFactor float32) {
	s.forAllVoices3d_internal(aVoiceHandle, func(ch int) {
		s.m3dData[ch].m3dAttenuationModel = aAttenuationModel
		s.m3dData[ch].m3dAttenuationRolloff = aAttenuationRolloffFactor
	})
}

// Set3dSourceDopplerFactor mirrors Soloud::set3dSourceDopplerFactor.
func (s *Soloud) Set3dSourceDopplerFactor(aVoiceHandle Handle, aDopplerFactor float32) {
	s.forAllVoices3d_internal(aVoiceHandle, func(ch int) {
		s.m3dData[ch].m3dDopplerFactor = aDopplerFactor
	})
}
