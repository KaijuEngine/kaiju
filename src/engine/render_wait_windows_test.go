package engine

import (
	"runtime"
	"sync"
	"testing"
	"time"
)

func TestRenderWaitRejectsSelf(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := Host{renderThread: NewRenderThread(nil)}
	h.renderThread.threadID.Store(currentOSThreadID())
	if err := h.WaitForRenderThread(); err == nil {
		t.Fatal("render thread waited on itself")
	}
}

func TestRenderWaitRechecksLateNotification(t *testing.T) {
	var wait renderWait
	wait.initialize()
	if wait.wait == 0 {
		t.Skip("WaitOnAddress unavailable")
	}
	q := make(chan int, 1)
	done := make(chan int, 1)
	go func() {
		value, _ := renderReceive(&wait, q)
		done <- value
	}()
	defer func() { close(q); wait.notify() }()
	deadline := time.Now().Add(2 * time.Second)
	awaitWait := func() {
		t.Helper()
		for wait.waiting.Load() == 0 {
			if time.Now().After(deadline) {
				t.Fatal("receiver did not rearm its address wait")
			}
			runtime.Gosched()
		}
	}
	awaitWait()
	wait.notify() // Delayed notification for an already consumed request.
	awaitWait()
	q <- 7
	wait.notify()
	select {
	case v := <-done:
		if v != 7 {
			t.Fatal("lost request after late notification")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("render receiver did not wake")
	}
}

func TestRenderThreadConcurrentSenders(t *testing.T) {
	r := NewRenderThread(nil)
	r.requestWait.initialize()
	const count = 256
	var producers sync.WaitGroup
	for range 4 {
		producers.Go(func() {
			for range count {
				if err := r.enqueue(renderThreadRequest{prepare: true}); err != nil {
					t.Error(err)
				}
			}
		})
	}
	for range 4 * count {
		if req, ok := renderReceive(&r.requestWait, r.requests); !ok || !req.prepare {
			t.Fatal("unexpected render request")
		}
	}
	producers.Wait()
}

func TestRenderWaitClose(t *testing.T) {
	var wait renderWait
	wait.initialize()
	for i := range 100 {
		q := make(chan int, 1)
		if i%2 == 0 {
			close(q)
			wait.notify()
		} else {
			go func() { close(q); wait.notify() }()
		}
		if _, ok := renderReceive(&wait, q); ok {
			t.Fatal("received a value after close")
		}
	}
}

func BenchmarkRenderWait(b *testing.B) {
	for _, mode := range []string{"channel", "address", "bidirectional"} {
		b.Run(mode, func(b *testing.B) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			r := NewRenderThread(nil)
			if mode != "channel" {
				r.requestWait.initialize()
				if r.requestWait.wait == 0 {
					b.Skip("WaitOnAddress unavailable")
				}
			}
			var replyWait renderWait
			if mode == "bidirectional" {
				replyWait.initialize()
			}
			replies := make(chan bool, 1)
			go func() {
				runtime.LockOSThread()
				defer runtime.UnlockOSThread()
				for {
					req, _ := renderReceive(&r.requestWait, r.requests)
					replies <- req.stop
					if mode == "bidirectional" {
						replyWait.notify()
					}
					if req.stop {
						return
					}
				}
			}()
			b.ReportAllocs()
			for b.Loop() {
				if err := r.enqueue(renderThreadRequest{}); err != nil {
					b.Fatal(err)
				}
				if mode == "bidirectional" {
					renderReceive(&replyWait, replies)
				} else {
					<-replies
				}
			}
			if err := r.enqueue(renderThreadRequest{stop: true}); err != nil {
				b.Fatal(err)
			}
			<-replies
		})
	}
}
