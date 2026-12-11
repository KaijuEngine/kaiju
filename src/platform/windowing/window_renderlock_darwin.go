//go:build !ios

package windowing

func (w *Window) RenderLock()          { renderMu.Lock() }
func (w *Window) RenderUnlock()        { renderMu.Unlock() }
func (w *Window) IsInLiveResize() bool { return tracking.Load() }
