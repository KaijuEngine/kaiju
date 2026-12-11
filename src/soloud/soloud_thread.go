package soloud

// This file corresponds to include/soloud_thread.h +
// src/core/soloud_thread.cpp (SoLoud 20200207).
//
// The C++ file has Win32 (CRITICAL_SECTION/CreateThread) and pthreads
// branches; both map to the same Go primitives per plan §3.6:
//   - CRITICAL_SECTION / pthread_mutex_t -> sync.Mutex
//   - CreateThread / pthread_create      -> goroutine
//   - Sleep / nanosleep                  -> time.Sleep
//   - WaitForSingleObject / pthread_join -> channel close/receive
//
// The audio-mutex discipline (lockAudioMutex_internal / FOR_ALL_VOICES_PRE)
// introduced in Phase 3 preserves the C++ acquire/release order exactly.

import (
	"sync"
	"sync/atomic"
	"time"
)

// ThreadFunction mirrors typedef void (*threadFunction)(void *aParam).
// The C++ void* parameter becomes Go's any.
type ThreadFunction func(aParam any)

// ThreadHandleData mirrors struct ThreadHandleData. The OS thread handle is
// replaced by a channel closed when the thread function returns; Wait uses
// it to implement WaitForSingleObject/pthread_join.
type ThreadHandleData struct {
	done chan struct{}
}

// ThreadHandle mirrors typedef ThreadHandleData* ThreadHandle.
type ThreadHandle = *ThreadHandleData

// MutexHandle mirrors the void* returned by Thread::createMutex().
type MutexHandle = *sync.Mutex

// CreateMutex mirrors Thread::createMutex().
func CreateMutex() MutexHandle {
	return new(sync.Mutex)
}

// DestroyMutex mirrors Thread::destroyMutex(void *aHandle). CRITICAL_SECTION
// deletion is a GC no-op in Go; the nil check of the C++ code is kept.
func DestroyMutex(aHandle MutexHandle) {
	if aHandle != nil {
		*aHandle = sync.Mutex{}
	}
}

// LockMutex mirrors Thread::lockMutex(void *aHandle).
func LockMutex(aHandle MutexHandle) {
	if aHandle != nil {
		aHandle.Lock()
	}
}

// UnlockMutex mirrors Thread::unlockMutex(void *aHandle).
func UnlockMutex(aHandle MutexHandle) {
	if aHandle != nil {
		aHandle.Unlock()
	}
}

// CreateThread mirrors Thread::createThread(threadFunction, void*).
// The thread runs the function with the parameter, mirroring the C++
// soloud_thread_data trampoline.
func CreateThread(aThreadFunction ThreadFunction, aParameter any) ThreadHandle {
	h := &ThreadHandleData{done: make(chan struct{})}
	go func() {
		defer close(h.done)
		aThreadFunction(aParameter)
	}()
	return h
}

// Sleep mirrors Thread::sleep(int aMSec) (Sleep/nanosleep).
func Sleep(aMSec int) {
	time.Sleep(time.Duration(aMSec) * time.Millisecond)
}

// Wait mirrors Thread::wait(ThreadHandle) (WaitForSingleObject INFINITE /
// pthread_join).
func Wait(aThreadHandle ThreadHandle) {
	if aThreadHandle != nil {
		<-aThreadHandle.done
	}
}

// Release mirrors Thread::release(ThreadHandle) (CloseHandle + delete).
// The goroutine resource itself is GC-managed; nothing to free.
func Release(aThreadHandle ThreadHandle) {
}

// GetTimeMillis mirrors Thread::getTimeMillis() (GetTickCount /
// CLOCK_REALTIME). The C++ return type is int (32-bit wrap after ~24.9
// days); keep the same 32-bit truncation.
func GetTimeMillis() int {
	return int(int32(time.Now().UnixMilli()))
}

// MAX_THREADPOOL_TASKS mirrors #define MAX_THREADPOOL_TASKS 1024.
const MAX_THREADPOOL_TASKS = 1024

// PoolTask mirrors abstract class Thread::PoolTask.
type PoolTask interface {
	// Work mirrors virtual void work().
	Work()
}

// Pool mirrors class Thread::Pool. The task array, round-robin counter and
// max-task count keep the exact C++ data structure and semantics
// (including the wrap-on-steal behavior of getWork), guarded by a
// sync.Mutex instead of CRITICAL_SECTION.
type Pool struct {
	// mThreadCount mirrors int mThreadCount.
	mThreadCount int
	// mThread mirrors ThreadHandle *mThread.
	mThread []ThreadHandle
	// mWorkMutex mirrors void *mWorkMutex.
	mWorkMutex MutexHandle
	// mTaskArray mirrors PoolTask *mTaskArray[MAX_THREADPOOL_TASKS].
	mTaskArray [MAX_THREADPOOL_TASKS]PoolTask
	// mMaxTask mirrors int mMaxTask.
	mMaxTask int
	// mRobin mirrors int mRobin.
	mRobin int
	// mRunning mirrors volatile int mRunning. atomic gives the same
	// cross-thread visibility as the C++ volatile.
	mRunning atomic.Int32
}

// NewPool mirrors Pool::Pool(): known/empty state.
func NewPool() *Pool {
	p := &Pool{}
	p.mRunning.Store(0)
	p.mThreadCount = 0
	p.mThread = nil
	p.mWorkMutex = nil
	p.mRobin = 0
	p.mMaxTask = 0
	for i := 0; i < MAX_THREADPOOL_TASKS; i++ {
		p.mTaskArray[i] = nil
	}
	return p
}

// Destroy mirrors Pool::~Pool(): signals threads to stop and waits for
// them. Work may be unfinished, exactly as the C++ destructor documents.
func (p *Pool) Destroy() {
	p.mRunning.Store(0)
	for i := 0; i < p.mThreadCount; i++ {
		Wait(p.mThread[i])
		Release(p.mThread[i])
	}
	p.mThread = nil
	if p.mWorkMutex != nil {
		DestroyMutex(p.mWorkMutex)
		p.mWorkMutex = nil
	}
}

// poolWorker mirrors the static poolWorker() function.
func poolWorker(aParam any) {
	myPool := aParam.(*Pool)
	for myPool.mRunning.Load() != 0 {
		t := myPool.GetWork()
		if t == nil {
			Sleep(1)
		} else {
			t.Work()
		}
	}
}

// Init mirrors Pool::init(int aThreadCount). For thread count 0, work is
// done at AddWork call time.
func (p *Pool) Init(aThreadCount int) {
	if aThreadCount > 0 {
		p.mMaxTask = 0
		p.mWorkMutex = CreateMutex()
		p.mRunning.Store(1)
		p.mThreadCount = aThreadCount
		p.mThread = make([]ThreadHandle, aThreadCount)
		for i := 0; i < p.mThreadCount; i++ {
			p.mThread[i] = CreateThread(poolWorker, p)
		}
	}
}

// AddWork mirrors Pool::addWork(PoolTask *aTask). The task object is not
// automatically deleted when work is done (GC owns it in Go).
func (p *Pool) AddWork(aTask PoolTask) {
	if p.mThreadCount == 0 {
		aTask.Work()
	} else {
		if p.mWorkMutex != nil {
			LockMutex(p.mWorkMutex)
		}
		if p.mMaxTask == MAX_THREADPOOL_TASKS {
			// If we're at max tasks, do the task on calling thread
			// (we're in trouble anyway, might as well slow down adding more work)
			if p.mWorkMutex != nil {
				UnlockMutex(p.mWorkMutex)
			}
			aTask.Work()
		} else {
			p.mTaskArray[p.mMaxTask] = aTask
			p.mMaxTask++
			if p.mWorkMutex != nil {
				UnlockMutex(p.mWorkMutex)
			}
		}
	}
}

// GetWork mirrors Pool::getWork(): called from worker threads; returns nil
// if no work is available. The round-robin index plus swap-with-last
// removal is kept exactly.
func (p *Pool) GetWork() PoolTask {
	var t PoolTask
	if p.mWorkMutex != nil {
		LockMutex(p.mWorkMutex)
	}
	if p.mMaxTask > 0 {
		r := p.mRobin % p.mMaxTask
		p.mRobin++
		t = p.mTaskArray[r]
		p.mTaskArray[r] = p.mTaskArray[p.mMaxTask-1]
		p.mMaxTask--
	}
	if p.mWorkMutex != nil {
		UnlockMutex(p.mWorkMutex)
	}
	return t
}
