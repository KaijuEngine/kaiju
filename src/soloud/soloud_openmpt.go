package soloud

// This file corresponds to include/soloud_openmpt.h +
// src/audiosource/openmpt/soloud_openmpt.cpp (SoLoud 20200207).
//
// Openmpt plays tracker modules through the EXTERNAL libopenmpt library,
// which soloud_openmpt_dll.c dlopen's at runtime (LoadLibraryA on Windows,
// dlopen elsewhere). Per plan §1 (non-goals) and §14 (decision point), the
// port ships the 1:1 graceful-failure path only: when the library is
// absent, every openmpt_module_* shim behaves exactly like the C version
// with a missing DLL (create returns NULL, read returns 0), so
//
//   - OpenmptInstance is constructed with mModfile == 0 / mPlaying == false,
//     getAudio() returns 0 and hasEnded() reports true (the voice ends
//     immediately — the same observable behavior as the C++ with no DLL), and
//   - Openmpt::loadFile reports the failure to the caller. The C++ conflates
//     "DLL missing" and "module invalid" into FILE_LOAD_FAILED; the plan
//     (§1: "returns DLL_NOT_FOUND-style error when the library is absent")
//     asks the port to distinguish them, so a missing library returns
//     DLL_NOT_FOUND and a present-but-unparsable module keeps the 1:1
//     FILE_LOAD_FAILED.
//
// A pure-Go mod player is a possible follow-up project, out of scope for
// parity (plan §14).
//
// Deviations from the C++ (all documented, none behavioral on the graceful
// path):
//   - ~OpenmptInstance's openmpt_module_destroy is re-homed onto
//     runtime.AddCleanup: the module handle is foreign memory that Go's GC
//     cannot free, so the destroy must run when the instance becomes
//     unreachable (the C++ dtor's exact trigger, expressed in Go).
//   - ~Openmpt's stop() side effect is dropped: AudioSource::stop() only
//     acts through the engine (mSoloud), which the Go GC cannot reach; the
//     engine stops voices explicitly and mData is GC'd (the same treatment
//     every other ported dtor got).

import (
	"math"
	"runtime"
)

// Openmpt mirrors class SoLoud::Openmpt.
type Openmpt struct {
	AudioSource
	// mData mirrors char *mData: the raw module file image.
	mData []byte
	// mDataLen mirrors unsigned int mDataLen.
	mDataLen uint32
}

// OpenmptInstance mirrors class SoLoud::OpenmptInstance.
type OpenmptInstance struct {
	AudioSourceInstance
	// mParent mirrors Openmpt *mParent.
	mParent *Openmpt
	// mModfile mirrors void *mModfile: the opaque libopenmpt module handle.
	// 0 mirrors NULL (the DLL-absent / create-failed state).
	mModfile uintptr
	// mPlaying mirrors int mPlaying (only ever 0/1 in the C++).
	mPlaying bool
}

// NewOpenmptInstance mirrors OpenmptInstance::OpenmptInstance(Openmpt *aParent).
func NewOpenmptInstance(aParent *Openmpt) *OpenmptInstance {
	i := NewAudioSourceInstance()
	o := &OpenmptInstance{
		AudioSourceInstance: *i,
	}
	o.mParent = aParent
	// mModfile = openmpt_module_create_from_memory(mParent->mData,
	//   mParent->mDataLen, NULL, NULL, NULL);
	o.mModfile = openmptModuleCreateFromMemory(aParent.mData, aParent.mDataLen)
	// mPlaying = mModfile != NULL;
	o.mPlaying = o.mModfile != 0
	o.vGetAudio = o.getAudio
	o.vHasEnded = o.hasEnded
	// ~OpenmptInstance: openmpt_module_destroy(mModfile) when unreachable.
	// The cleanup argument is the handle value itself so the closure never
	// references the dying instance.
	if o.mModfile != 0 {
		mod := o.mModfile
		runtime.AddCleanup(o, openmptModuleDestroy, mod)
	}
	return o
}

// getAudio mirrors OpenmptInstance::getAudio.
func (o *OpenmptInstance) getAudio(aBuffer []float32, aSamplesToRead uint, aBufferSize uint) uint {
	if o.mModfile == 0 {
		return 0
	}
	s := int(aSamplesToRead)
	var outofs uint

	for s != 0 && o.mPlaying {
		samples := 512
		if s < samples {
			samples = s
		}
		// openmpt_module_read_float_stereo(mModfile, (int)floor(mSamplerate),
		//   samples, aBuffer + outofs, aBuffer + outofs + aBufferSize);
		res := openmptModuleReadFloatStereo(o.mModfile,
			int(math.Floor(float64(o.mSamplerate))),
			samples,
			aBuffer[outofs:outofs+uint(samples)],
			aBuffer[outofs+aBufferSize:outofs+aBufferSize+uint(samples)])
		if res == 0 {
			o.mPlaying = false
			return outofs
		}
		outofs += uint(samples)
		s -= samples
	}

	return outofs
}

// hasEnded mirrors OpenmptInstance::hasEnded.
func (o *OpenmptInstance) hasEnded() bool {
	return !o.mPlaying
}

// asInstance returns the embedded AudioSourceInstance (the mixer's view).
func (o *OpenmptInstance) asInstance() *AudioSourceInstance {
	return &o.AudioSourceInstance
}

// LoadMem mirrors result Openmpt::loadMem(const unsigned char *aMem,
// unsigned int aLength, bool aCopy, bool aTakeOwnership).
func (o *Openmpt) LoadMem(aMem []byte, aLength uint32, aCopy bool, aTakeOwnership bool) Result {
	mf := NewMemoryFile()
	res := mf.OpenMem(aMem, aLength, aCopy, aTakeOwnership)
	if res != SO_NO_ERROR {
		return res
	}
	return o.LoadFile(mf)
}

// Load mirrors result Openmpt::load(const char *aFilename).
func (o *Openmpt) Load(aFilename string) Result {
	df := NewDiskFile()
	res := df.Open(aFilename)
	if res != SO_NO_ERROR {
		return res
	}
	return o.LoadFile(df)
}

// LoadFile mirrors result Openmpt::loadFile(File *aFile).
func (o *Openmpt) LoadFile(aFile File) Result {
	if o.mData != nil {
		// delete[] mData — GC no-op; the 1:1 state reset is kept below.
		o.mData = nil
	}

	o.mDataLen = aFile.Length()
	o.mData = make([]byte, o.mDataLen)
	// The C++ OOM branch (new char[] returning NULL) cannot happen in Go;
	// make either succeeds or panics, so the OUT_OF_MEMORY path is
	// unreachable by construction.
	aFile.Read(o.mData)

	// void *mpf = openmpt_module_create_from_memory(mData, mDataLen, ...);
	mpf := openmptModuleCreateFromMemory(o.mData, o.mDataLen)
	if mpf == 0 {
		o.mData = nil
		o.mDataLen = 0
		if !openmptLoadDLL() {
			// Plan §1/§14: the library itself is absent — the graceful
			// DLL_NOT_FOUND path (the C++ returns FILE_LOAD_FAILED here;
			// see the file header for the documented split).
			return DLL_NOT_FOUND
		}
		return FILE_LOAD_FAILED
	}
	openmptModuleDestroy(mpf)
	return 0
}

// NewOpenmpt mirrors Openmpt::Openmpt().
func NewOpenmpt() *Openmpt {
	o := &Openmpt{
		AudioSource: *NewAudioSource(),
	}
	o.mBaseSamplerate = 44100
	o.mChannels = 2
	o.vCreateInstance = o.createInstance
	return o
}

// createInstance mirrors AudioSourceInstance *Openmpt::createInstance().
func (o *Openmpt) createInstance() *AudioSourceInstance {
	return NewOpenmptInstance(o).asInstance()
}
