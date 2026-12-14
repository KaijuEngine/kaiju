//go:build !windows

package engine

type renderWait struct{}

func (*renderWait) initialize() {}
func (*renderWait) notify()     {}
func renderReceive[T any](_ *renderWait, queue <-chan T) (T, bool) {
	value, ok := <-queue
	return value, ok
}
