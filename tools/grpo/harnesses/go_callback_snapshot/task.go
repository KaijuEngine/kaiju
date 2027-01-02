package exercise

import (
	"sync"
)

type Bus struct {
	mu sync.Mutex
	f  []func()
}

func (b *Bus) Add(f func()) { b.mu.Lock(); defer b.mu.Unlock(); b.f = append(b.f, f) }
func (b *Bus) Notify() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, f := range b.f {
		f()
	}
}
