/******************************************************************************/
/* scratch.go                                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import "sync"

// scratchList is a free list of reusable working memory for layout passes.
// Unlike sync.Pool, the garbage collector never empties it, so frames keep
// reusing the same buffers and stay allocation-free after a collection. It
// holds at most as many values as were ever borrowed at the same time.
type scratchList[T any] struct {
	mu   sync.Mutex
	free []*T
}

// get borrows a value, creating one only when every value is in use.
func (s *scratchList[T]) get() *T {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n := len(s.free); n > 0 {
		v := s.free[n-1]
		s.free[n-1] = nil
		s.free = s.free[:n-1]
		return v
	}
	return new(T)
}

// put returns a borrowed value. The caller must have dropped any references
// the value holds that should not be kept alive.
func (s *scratchList[T]) put(v *T) {
	s.mu.Lock()
	s.free = append(s.free, v)
	s.mu.Unlock()
}
