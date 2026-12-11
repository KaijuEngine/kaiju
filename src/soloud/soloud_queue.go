package soloud

// This file corresponds to include/soloud_queue.h +
// src/core/soloud_queue.cpp (SoLoud 20200207).
//
// Porting notes:
//   - QueueInstance embeds AudioSourceInstance and installs its getAudio /
//     hasEnded overrides through the vtable fields (the Phase 2 virtual
//     dispatch convention, see soloud_audiosource.go).
//   - The C++ `delete mParent->mSource[mParent->mReadIndex]` inside
//     QueueInstance::getAudio becomes a GC no-op; the structural change
//     (nil out the slot) is kept 1:1 (plan §3.5).
//   - The C++ QueueInstance dtor is empty; nothing to port.

// SOLOUD_QUEUE_MAX mirrors #define SOLOUD_QUEUE_MAX 32.
const SOLOUD_QUEUE_MAX = 32

// QueueInstance mirrors class SoLoud::QueueInstance.
type QueueInstance struct {
	AudioSourceInstance
	// mParent: parent queue.
	mParent *Queue
}

// NewQueueInstance mirrors QueueInstance::QueueInstance(Queue *aParent).
func NewQueueInstance(aParent *Queue) *QueueInstance {
	i := NewAudioSourceInstance()
	q := &QueueInstance{
		AudioSourceInstance: *i,
	}
	q.mParent = aParent
	q.mFlags |= PROTECTED
	q.vGetAudio = q.getAudio
	q.vHasEnded = q.hasEnded
	return q
}

// asInstance returns the embedded AudioSourceInstance (the mixer's view).
func (q *QueueInstance) asInstance() *AudioSourceInstance {
	return &q.AudioSourceInstance
}

// getAudio mirrors QueueInstance::getAudio.
func (q *QueueInstance) getAudio(aBuffer []float32, aSamplesToRead uint, aBufferSize uint) uint {
	if q.mParent.mCount == 0 {
		return 0
	}
	copycount := aSamplesToRead
	copyofs := uint(0)
	for copycount != 0 && q.mParent.mCount != 0 {
		readcount := q.mParent.mSource[q.mParent.mReadIndex].GetAudio(aBuffer[copyofs:], copycount, aBufferSize)
		copyofs += readcount
		copycount -= readcount
		if q.mParent.mSource[q.mParent.mReadIndex].HasEnded() {
			// delete mParent->mSource[mParent->mReadIndex] — GC no-op;
			// the slot is nilled 1:1.
			q.mParent.mSource[q.mParent.mReadIndex] = nil
			q.mParent.mReadIndex = (q.mParent.mReadIndex + 1) % SOLOUD_QUEUE_MAX
			q.mParent.mCount--
			q.mLoopCount++
		}
	}
	return copyofs
}

// hasEnded mirrors QueueInstance::hasEnded.
func (q *QueueInstance) hasEnded() bool {
	return q.mLoopCount != 0 && q.mParent.mCount == 0
}

// Queue mirrors class SoLoud::Queue.
type Queue struct {
	AudioSource
	// mReadIndex / mWriteIndex / mCount: ring state.
	mReadIndex  uint
	mWriteIndex uint
	mCount      uint
	// mSource: the queued instances.
	mSource [SOLOUD_QUEUE_MAX]*AudioSourceInstance
	// mInstance: instance of the queue.
	mInstance *QueueInstance
	// mQueueHandle: handle of the queue's channel.
	mQueueHandle Handle
}

// NewQueue mirrors Queue::Queue().
func NewQueue() *Queue {
	q := &Queue{
		AudioSource: *NewAudioSource(),
	}
	q.mQueueHandle = 0
	q.mInstance = nil
	q.mReadIndex = 0
	q.mWriteIndex = 0
	q.mCount = 0
	for i := 0; i < SOLOUD_QUEUE_MAX; i++ {
		q.mSource[i] = nil
	}
	q.vCreateInstance = q.createInstance
	return q
}

// createInstance mirrors QueueInstance *Queue::createInstance().
func (q *Queue) createInstance() *AudioSourceInstance {
	if q.mInstance != nil {
		q.Stop()
		q.mInstance = nil
	}
	q.mInstance = NewQueueInstance(q)
	return q.mInstance.asInstance()
}

// findQueueHandle mirrors Queue::findQueueHandle: find the channel the
// queue is playing on to calculate handle..
func (q *Queue) findQueueHandle() {
	for i := 0; q.mQueueHandle == 0 && i < int(q.mSoloud.mHighestVoice); i++ {
		if q.mSoloud.mVoice[i] == q.mInstance.asInstance() {
			q.mQueueHandle = q.mSoloud.getHandleFromVoice_internal(uint(i))
		}
	}
}

// Play mirrors Queue::play(AudioSource &aSound): play sound through the
// queue.
func (q *Queue) Play(aSound *AudioSource) Result {
	if q.mSoloud == nil {
		return INVALID_PARAMETER
	}

	q.findQueueHandle()

	if q.mQueueHandle == 0 {
		return INVALID_PARAMETER
	}

	if q.mCount >= SOLOUD_QUEUE_MAX {
		return OUT_OF_MEMORY
	}

	if aSound.mAudioSourceID == 0 {
		aSound.mAudioSourceID = q.mSoloud.mAudioSourceID
		q.mSoloud.mAudioSourceID++
	}

	instance := aSound.CreateInstance()

	if instance == nil {
		return OUT_OF_MEMORY
	}
	instance.Init(aSound, 0)
	instance.mAudioSourceID = aSound.mAudioSourceID

	q.mSoloud.lockAudioMutex_internal()
	q.mSource[q.mWriteIndex] = instance
	q.mWriteIndex = (q.mWriteIndex + 1) % SOLOUD_QUEUE_MAX
	q.mCount++
	q.mSoloud.unlockAudioMutex_internal()

	return SO_NO_ERROR
}

// GetQueueCount mirrors Queue::getQueueCount(): number of audio sources
// queued for replay.
func (q *Queue) GetQueueCount() uint {
	var count uint
	q.mSoloud.lockAudioMutex_internal()
	count = q.mCount
	q.mSoloud.unlockAudioMutex_internal()
	return count
}

// IsCurrentlyPlaying mirrors Queue::isCurrentlyPlaying(AudioSource &aSound):
// is this audio source currently playing?
func (q *Queue) IsCurrentlyPlaying(aSound *AudioSource) bool {
	if q.mCount == 0 || aSound.mAudioSourceID == 0 {
		return false
	}
	q.mSoloud.lockAudioMutex_internal()
	res := q.mSource[q.mReadIndex].mAudioSourceID == aSound.mAudioSourceID
	q.mSoloud.unlockAudioMutex_internal()
	return res
}

// SetParamsFromAudioSource mirrors Queue::setParamsFromAudioSource(
// AudioSource &aSound): set params by reading them from an audio source.
func (q *Queue) SetParamsFromAudioSource(aSound *AudioSource) Result {
	q.mChannels = aSound.mChannels
	q.mBaseSamplerate = aSound.mBaseSamplerate

	return SO_NO_ERROR
}

// SetParams mirrors Queue::setParams(float aSamplerate,
// unsigned int aChannels = 2): set params manually.
func (q *Queue) SetParams(aSamplerate float32, aChannels uint) Result {
	if aChannels < 1 || aChannels > MAX_CHANNELS {
		return INVALID_PARAMETER
	}
	q.mChannels = aChannels
	q.mBaseSamplerate = aSamplerate
	return SO_NO_ERROR
}
