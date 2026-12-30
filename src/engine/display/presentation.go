// Copyright (c) 2015-present Brent Farris. MIT License.

package display

// PresentMode is a game preference. Save this value, since the actual
// presentation policy can change with the display or renderer.
type PresentMode uint8

const (
	PresentModeAuto PresentMode = iota // Vulkan prefers Mailbox, then Immediate (may tear), then FIFO.
	PresentModeVSync
	PresentModeNoVSync // Allow tearing when supported.
	PresentModeMailbox
)

func (m PresentMode) Valid() bool { return m <= PresentModeMailbox }

// PresentationPolicy describes what the renderer configured, not measured
// latency or frame rate. DXGI flip can drop queued frames like Mailbox but
// does not provide Vulkan's single-entry queue guarantee.
type PresentationPolicy string

const (
	PresentationNone        PresentationPolicy = ""
	PresentationFIFO        PresentationPolicy = "FIFO"
	PresentationMailbox     PresentationPolicy = "Mailbox"
	PresentationImmediate   PresentationPolicy = "Immediate"
	PresentationDXGIFlip    PresentationPolicy = "DXGIFlip"
	PresentationDXGIVSync   PresentationPolicy = "DXGIVSync"
	PresentationDXGITearing PresentationPolicy = "DXGITearing"
)

// PresentationStatus is a snapshot for a game's display menu. Supported
// describes the renderer's controls. A normal fallback is not an error.
type PresentationStatus struct {
	Requested PresentMode
	Active    PresentationPolicy
	Supported bool
	Pending   bool
	LastError error
}
