package exercise

import (
	"sync"
)

type Signal struct {
	once sync.Once
	c    chan struct{}
}

func NewSignal() *Signal                { return &Signal{c: make(chan struct{})} }
func (s *Signal) Done() <-chan struct{} { return s.c }
func (s *Signal) Stop() {
	select {
	case s.c <- struct{}{}:
	default:
	}
}
