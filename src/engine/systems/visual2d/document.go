package visual2d

import (
	"fmt"
	"strings"
)

const DocumentVersion = 1

// Header is embedded in each authored 2D document. Kind is the lowercase
// extension without its dot. Keep ContentID's spelling for Content discovery.
type Header struct {
	ContentID string
	Kind      string `json:"kind"`
	Version   uint32 `json:"version"`
}

// Ref points to one element in a document. IDs are opaque and case-sensitive.
// The containing field constrains the expected document and element types.
type Ref struct {
	ContentID string
	ID        string `json:"id"`
}

// ValidID rejects paths and the fragment separator reserved by Content.
func ValidID(id string) bool {
	return id != "" && strings.TrimSpace(id) == id && !strings.HasPrefix(id, ".") &&
		!strings.ContainsAny(id, "/\\:*?\"<>|#\x00\r\n\t")
}

// Validate checks the document boundary before decoding kind-specific data.
// expected is supplied by the importer from the manifest ID and extension.
func (h Header) Validate(contentID, kind string) error {
	if !ValidID(h.ContentID) || h.ContentID != contentID {
		return fmt.Errorf("2D document ID %q does not match Content ID %q", h.ContentID, contentID)
	}
	if h.Kind != kind {
		return fmt.Errorf("expected %q document, found %q", kind, h.Kind)
	}
	switch h.Kind {
	case "sprite", "tileset", "anim", "sequence", "atlas", "rig":
	default:
		return fmt.Errorf("unknown 2D document kind %q", h.Kind)
	}
	if h.Version != DocumentVersion {
		return fmt.Errorf("unsupported %s version %d", kind, h.Version)
	}
	return nil
}
