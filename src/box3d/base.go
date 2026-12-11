// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

// NullIndex indicates null for interfaces that work with indices instead of pointers.
const NullIndex = -1

// Box3D constants from include/box3d/constants.h.
const (
	MaxWorkers                 = 32
	MaxTasks                   = 256
	GraphColorCount            = 24
	MinFrictionWeight          = float32(1e-10)
	MaxWorlds                  = 128
	MaxRotation                = float32(0.25 * PI)
	ContactRecycleAngularDist  = float32(0.99240388)
	AABBMarginFraction         = float32(0.125)
	TimeToSleep                = float32(0.5)
	MaxRestitutionIterations   = 63
	MaxManifolds               = 8
	MaxManifoldPoints          = 4
	GyroscopicIterations       = 1
	MaxHullVertices            = 128
	MaxHullFaces               = 128
	MaxHullEdges               = 128
	ParallelEdgeTol            = float32(0.005)
	MaxShapeCastPoints         = MaxHullVertices
	ShapePower                 = 22
	ChildPower                 = 64 - 2*ShapePower
	MaxShapes                  = 1 << ShapePower
	MaxChildShapes             = 1 << ChildPower
	ShapeMask                  = MaxShapes - 1
	ChildMask                  = MaxChildShapes - 1

	b3SecretCookie = 1152023
	b3Alignment    = 32
	b3HashInit     = uint32(5381)
)

// HashInit is the initial seed for the djb2 Hash function.
const HashInit uint32 = b3HashInit

var b3LengthUnitsPerMeter float32 = 1.0

// SetLengthUnitsPerMeter configures Box3D length units per meter. Must be set before creating worlds.
func SetLengthUnitsPerMeter(lengthUnits float32) {
	if !(IsValidFloat(lengthUnits) && lengthUnits > 0.0) {
		b3Log("invalid input: IsValidFloat(lengthUnits) && lengthUnits > 0.0 in SetLengthUnitsPerMeter\n")
		b3Assert(false, "IsValidFloat(lengthUnits) && lengthUnits > 0.0")
		return
	}
	b3LengthUnitsPerMeter = lengthUnits
}

// GetLengthUnitsPerMeter returns the current length units per meter.
func GetLengthUnitsPerMeter() float32 {
	return b3LengthUnitsPerMeter
}

// Huge returns the sanity coordinate bound (1.0e5 * lengthUnits).
func Huge() float32 {
	return 1.0e5 * b3LengthUnitsPerMeter
}

// LinearSlop returns the small collision and constraint tolerance in length units.
func LinearSlop() float32 {
	return float32(0.005 * b3LengthUnitsPerMeter)
}

// MinCapsuleLength returns the minimum length of a capsule.
func MinCapsuleLength() float32 {
	return LinearSlop()
}

// OverlapSlop returns the overlap distance tolerance.
func OverlapSlop() float32 {
	return 0.1 * LinearSlop()
}

// SpeculativeDistance returns the speculative collision distance.
func SpeculativeDistance() float32 {
	return float32(4.0 * LinearSlop())
}

// MeshRestOffset returns the mesh contact rest offset.
func MeshRestOffset() float32 {
	return 1.0 * LinearSlop()
}

// ContactRecycleDistance returns the contact recycling distance.
func ContactRecycleDistance() float32 {
	return 10.0 * LinearSlop()
}

// MaxAABBMargin returns the maximum AABB fattening margin.
func MaxAABBMargin() float32 {
	return float32(0.05 * b3LengthUnitsPerMeter)
}

// AssertFcn is the callback for internal assertions. Return 0 to suppress panicking.
type AssertFcn func(condition string, fileName string, lineNumber int) int

// LogFcn is the callback for Box3D diagnostic log messages.
type LogFcn func(message string)

// Version numbering scheme (semver).
type Version struct {
	Major    int
	Minor    int
	Revision int
}

// GetVersion returns the current version of Box3D.
func GetVersion() Version {
	return Version{Major: 0, Minor: 2, Revision: 0}
}

// IsDoublePrecision returns true if compiled in double-precision mode (false in this Go port).
func IsDoublePrecision() bool {
	return false
}

// GetMaxManifoldPoints returns MaxManifoldPoints.
func GetMaxManifoldPoints() int {
	return MaxManifoldPoints
}

func b3DefaultAssertFcn(condition string, fileName string, lineNumber int) int {
	fmt.Printf("BOX3D ASSERTION: %s, %s, line %d\n", condition, fileName, lineNumber)
	return 1
}

var b3AssertHandler AssertFcn = b3DefaultAssertFcn

// SetAssertFcn overrides the default assertion callback.
func SetAssertFcn(assertFcn AssertFcn) {
	if assertFcn == nil {
		b3Assert(false, "assertFcn != nil")
		return
	}
	b3AssertHandler = assertFcn
}

func b3Assert(cond bool, msg string) {
	if cond {
		return
	}
	_, file, line, _ := runtime.Caller(1)
	if b3AssertHandler != nil && b3AssertHandler(msg, file, line) != 0 {
		panic(fmt.Sprintf("box3d assertion failed: %s (%s:%d)", msg, file, line))
	}
}

var b3ValidationEnabled = false

func b3Validate(cond bool, msg string) {
	if !b3ValidationEnabled || cond {
		return
	}
	_, file, line, _ := runtime.Caller(1)
	if b3AssertHandler != nil && b3AssertHandler(msg, file, line) != 0 {
		panic(fmt.Sprintf("box3d validation failed: %s (%s:%d)", msg, file, line))
	}
}

func b3DefaultLogFcn(message string) {
	fmt.Printf("Box3D: %s\n", message)
}

var b3LogHandler LogFcn = b3DefaultLogFcn

// SetLogFcn overrides the default logging callback.
func SetLogFcn(logFcn LogFcn) {
	b3Assert(logFcn != nil, "logFcn != nil")
	b3LogHandler = logFcn
}

func b3Log(format string, args ...any) {
	if b3LogHandler != nil {
		b3LogHandler(fmt.Sprintf(format, args...))
	}
}

var b3ByteCount atomic.Int64

// GetByteCount returns the tracked byte allocation count.
func GetByteCount() int64 {
	return b3ByteCount.Load()
}

func b3TrackAlloc(n int64) {
	if n != 0 {
		b3ByteCount.Add(n)
	}
}

func b3TrackFree(n int64) {
	if n != 0 {
		b3ByteCount.Add(-n)
	}
}

// Hash computes Box3D's folded djb2 hash (src/timer.c) used for determinism testing.
func Hash(hash uint32, data []byte) uint32 {
	result := hash
	i := 0
	count := len(data)
	for i+8 <= count {
		word := binary.LittleEndian.Uint64(data[i:])
		result = (result << 5) + result + uint32(word)
		result = (result << 5) + result + uint32(word>>32)
		i += 8
	}
	for i < count {
		result = (result << 5) + result + uint32(data[i])
		i++
	}
	return result
}

// b3Hash64NonZero hashes bytes with rapidhash and ensures a non-zero result.
func b3Hash64NonZero(bytes []byte) uint64 {
	if len(bytes) <= 0 {
		return 1
	}
	h := rapidhash(bytes)
	if h == 0 {
		return 1
	}
	return h
}

var b3Epoch = time.Now()

// GetTicks returns monotonic system ticks in nanoseconds since process start.
func GetTicks() uint64 {
	return uint64(time.Since(b3Epoch).Nanoseconds())
}

// GetMilliseconds returns elapsed milliseconds since ticks.
func GetMilliseconds(ticks uint64) float32 {
	now := GetTicks()
	if now <= ticks {
		return 0
	}
	return float32(float64(now-ticks) * 1e-6)
}

// GetMillisecondsAndReset returns elapsed milliseconds and updates *ticks.
func GetMillisecondsAndReset(ticks *uint64) float32 {
	now := GetTicks()
	elapsed := float32(0)
	if now > *ticks {
		elapsed = float32(float64(now-*ticks) * 1e-6)
	}
	*ticks = now
	return elapsed
}

// Yield yields the current goroutine.
func Yield() {
	runtime.Gosched()
}

// Sleep sleeps for the specified number of milliseconds.
func Sleep(milliseconds int) {
	if milliseconds > 0 {
		time.Sleep(time.Duration(milliseconds) * time.Millisecond)
	}
}

// Internal concurrency helpers mirroring core.h / platform.h.
type b3Mutex struct {
	mu sync.Mutex
}

func b3CreateMutex() *b3Mutex  { return &b3Mutex{} }
func b3DestroyMutex(*b3Mutex)  {}
func b3LockMutex(m *b3Mutex)   { m.mu.Lock() }
func b3UnlockMutex(m *b3Mutex) { m.mu.Unlock() }

type b3Semaphore struct {
	mu    sync.Mutex
	cond  *sync.Cond
	count int
}

func b3CreateSemaphore(initCount int) *b3Semaphore {
	s := &b3Semaphore{count: initCount}
	s.cond = sync.NewCond(&s.mu)
	return s
}

func b3DestroySemaphore(*b3Semaphore) {}

func b3WaitSemaphore(s *b3Semaphore) {
	s.mu.Lock()
	for s.count <= 0 {
		s.cond.Wait()
	}
	s.count--
	s.mu.Unlock()
}

func b3SignalSemaphore(s *b3Semaphore) {
	s.mu.Lock()
	s.count++
	s.cond.Signal()
	s.mu.Unlock()
}

type b3Thread struct {
	done chan struct{}
}

func b3CreateThread(fn func(any), ctx any, _ string) *b3Thread {
	t := &b3Thread{done: make(chan struct{})}
	go func() {
		defer close(t.done)
		fn(ctx)
	}()
	return t
}

func b3JoinThread(t *b3Thread) {
	if t != nil {
		<-t.done
	}
}
