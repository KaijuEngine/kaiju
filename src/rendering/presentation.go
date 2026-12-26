// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"kaijuengine.com/engine/display"
)

// Only native backends with configurable per-frame presentation implement
// this. WebGPU leaves presentation to the browser.
type framePresenter interface {
	ConfigurePresentation(display.PresentMode) display.PresentationPolicy
	End() error
}

func (g *GPUDevice) presentFrame(b framePresenter) error {
	status := g.PresentationStatus()
	policy := b.ConfigurePresentation(status.Requested)
	err := b.End()
	if err != nil {
		policy = status.Active
	}
	if status.Pending || status.LastError != nil || err != nil {
		g.presentation.finish(status.Requested, policy, err)
	}
	return err
}

// The game can change its request while the renderer is presenting or
// rebuilding. Only hold the lock to copy state, never during driver calls.
type presentationState struct {
	mu     sync.Mutex
	status display.PresentationStatus
}

func (p *presentationState) init(mode display.PresentMode) {
	if !mode.Valid() {
		slog.Warn("invalid initial presentation mode, using Auto", "mode", mode)
		mode = display.PresentModeAuto
	}
	p.status = display.PresentationStatus{Requested: mode, Supported: true, Pending: true}
}

// SetPresentMode coalesces requests until the renderer can apply the last one.
func (g *GPUDevice) SetPresentMode(mode display.PresentMode) error {
	if !mode.Valid() {
		return fmt.Errorf("invalid presentation mode %d", mode)
	}
	p := &g.presentation
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.status.Supported {
		return errors.New("renderer does not support presentation controls")
	}
	if p.status.Requested != mode || p.status.LastError != nil {
		p.status.Requested = mode
		p.status.Pending = true
	}
	return nil
}

// PresentationStatus is safe to read while the render thread is working.
func (g *GPUDevice) PresentationStatus() display.PresentationStatus {
	p := &g.presentation
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *presentationState) finish(request display.PresentMode, active display.PresentationPolicy, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status.Active = active
	p.status.Pending = p.status.Requested != request
	p.status.LastError = err
}

func (p *presentationState) invalidate() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status.Active = display.PresentationNone
	p.status.Pending = true
}
