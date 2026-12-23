package lighting

import (
	"errors"
	"strings"
)

const SurfaceGIVersion = 1

// SurfaceGI requests diffuse surface illumination. Its zero value is off
// and omitted from saved profiles, including overrides of an enabled default.
// Orders selects one bounce or propagation through sixteen orders. Temporal
// reuses propagation across frames. IndirectOnly selects the diagnostic view.
type SurfaceGI struct {
	Version       int  `json:"version"`
	Orders        int  `json:"orders"`
	Temporal      bool `json:"temporal"`
	GuideOpenings bool `json:"guideOpenings"`
	IndirectOnly  bool `json:"indirectOnly"`
}

func (g SurfaceGI) Validate() error {
	if g == (SurfaceGI{}) {
		return nil
	}
	if g.Version != SurfaceGIVersion {
		return errors.New("surfaceGI requires version 1")
	}
	if g.Orders != 1 && g.Orders != 16 {
		return errors.New("surfaceGI requires 1 or 16 orders, or clear the settings for off")
	}
	if g.Temporal && g.Orders != 16 {
		return errors.New("surfaceGI temporal propagation requires 16 orders")
	}
	return nil
}

func (g SurfaceGI) Enabled() bool {
	return g.Orders != 0 && g.Validate() == nil
}

// WithOrders resets flags that are unavailable in the new mode. Edits made
// afterwards still require validation, including explicit temporal requests.
func (g SurfaceGI) WithOrders(orders int) SurfaceGI {
	if orders == 0 {
		return SurfaceGI{}
	}
	g.Version, g.Orders = SurfaceGIVersion, orders
	if orders == 1 {
		g.Temporal = false
	}
	return g
}

// RequiresSurfaceGI checks all profiles reachable on this platform before
// startup allocates resources. A more specific off override wins.
func (c Config) RequiresSurfaceGI(platform string) bool {
	if c.Resolve("", platform).SurfaceGI.Enabled() {
		return true
	}
	for key := range c.Overrides {
		stage, _, _ := strings.Cut(key, "@")
		if stage != "" && c.Resolve(stage, platform).SurfaceGI.Enabled() {
			return true
		}
	}
	return false
}
