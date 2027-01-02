package exercise

import (
	"sync/atomic"
)

type Quota struct{ left atomic.Int64 }

func NewQuota(n int64) *Quota { q := new(Quota); q.left.Store(n); return q }
func (q *Quota) Left() int64  { return q.left.Load() }
func (q *Quota) Reserve(n int64) bool {
	if q.left.Load() < n {
		return false
	}
	q.left.Add(-n)
	return true
}
