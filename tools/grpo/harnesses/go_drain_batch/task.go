package exercise

import (
	"sync"
)

type Batch struct {
	mu sync.Mutex
	q  []int
}

func (b *Batch) Push(v int)   { b.mu.Lock(); defer b.mu.Unlock(); b.q = append(b.q, v) }
func (b *Batch) Drain() []int { b.mu.Lock(); defer b.mu.Unlock(); q := b.q; b.q = b.q[:0]; return q }
