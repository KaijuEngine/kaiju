package lighting

import "fmt"

// RayBackend selects the implementation of reflections and GI. Shadows
// and AO always use ray queries. Both auto and pipeline fall back to
// queries if the dedicated pipeline is unavailable for the current view.
// The enum fits in the profile's padding even on the raster-only path.
type RayBackend uint8

const (
	RayBackendAuto RayBackend = iota
	RayBackendQuery
	RayBackendPipeline
)

var rayBackendNames = [...]string{"auto", "query", "pipeline"}

func (b RayBackend) String() string {
	if b > RayBackendPipeline {
		return "unknown"
	}
	return rayBackendNames[b]
}

func (b RayBackend) MarshalText() ([]byte, error) {
	if b > RayBackendPipeline {
		return nil, fmt.Errorf("invalid ray tracing backend %d", b)
	}
	return []byte(b.String()), nil
}

func (b *RayBackend) UnmarshalText(text []byte) error {
	for i, name := range rayBackendNames {
		if string(text) == name {
			*b = RayBackend(i)
			return nil
		}
	}
	return fmt.Errorf("expected ray tracing backend auto, query or pipeline, got %q", text)
}
