package engine

import (
	"runtime"
	"sync"
	"testing"
)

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
	for _, mode := range []string{"channel", "address"} {
		b.Run(mode, func(b *testing.B) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			r := NewRenderThread(nil)
			if mode == "address" {
				r.requestWait.initialize()
				if r.requestWait.wait == 0 {
					b.Skip("WaitOnAddress unavailable")
				}
			}
			replies := make(chan bool, 1)
			go func() {
				runtime.LockOSThread()
				defer runtime.UnlockOSThread()
				for {
					req, _ := renderReceive(&r.requestWait, r.requests)
					replies <- req.stop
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
				<-replies
			}
			if err := r.enqueue(renderThreadRequest{stop: true}); err != nil {
				b.Fatal(err)
			}
			<-replies
		})
	}
}
