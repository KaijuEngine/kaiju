package authoring

import (
	"fmt"
	"kaijuengine.com/localization"
)

// Preserve diagnostic codes, exact paths, and the underlying cause. Only
// format errors we own. In particular, never split an error string on a path
// separator or use translated text as a printf format.
func (v *projectCheck) detail(err error) string {
	m := v.messages
	if m.Locale() == "" {
		return err.Error()
	}
	d, ok := err.(*localization.Diagnostic)
	if !ok {
		return err.Error()
	}
	a := d.Args
	switch d.Format {
	case "duplicate component ID %q":
		if len(a) != 1 {
			break
		}
		return m.FormatLabel("editor.validation.componentDuplicate", "duplicate component ID {id}", localization.Args{"id": fmt.Sprintf("%q", a[0])})
	case "unknown component ID %q":
		if len(a) != 1 {
			break
		}
		return m.FormatLabel("editor.validation.componentUnknown", "unknown component ID {id}", localization.Args{"id": fmt.Sprintf("%q", a[0])})
	case "missing layout for component %q":
		if len(a) != 1 {
			break
		}
		return m.FormatLabel("editor.validation.componentLayout", "missing layout for component {id}", localization.Args{"id": fmt.Sprintf("%q", a[0])})
	case "component %q: %w":
		if len(a) != 2 {
			break
		}
		cause, ok := a[1].(error)
		if !ok {
			break
		}
		nested := v.detail(cause)
		return m.FormatLabel("editor.validation.componentError", "component {id}: {error}", localization.Args{"id": fmt.Sprintf("%q", a[0]), "error": nested})
	case "asset %q not found":
		if len(a) != 1 {
			break
		}
		return m.FormatLabel("editor.validation.assetMissing", "asset {id} not found", localization.Args{"id": fmt.Sprintf("%q", a[0])})
	case "ambiguous asset %q, specify its ID":
		if len(a) != 1 {
			break
		}
		return m.FormatLabel("editor.validation.assetAmbiguous", "ambiguous asset {id}, specify its ID", localization.Args{"id": fmt.Sprintf("%q", a[0])})
	case "material has %d texture slots, cannot bind slot %d":
		if len(a) != 2 {
			break
		}
		return m.FormatLabel("editor.validation.slotMissing", "material has {count} texture slots, cannot bind slot {slot}", localization.Args{"count": a[0], "slot": a[1]})
	case "texture output requires a mesh with a material on this entity":
		return m.Label("editor.validation.textureOutput", d.Format)
	case "Stage edit lost on reopen":
		return m.Label("editor.validation.stageLost", d.Format)
	case "material edit lost on reopen":
		return m.Label("editor.validation.materialLost", d.Format)
	case "TerrainVT requires a mesh on this entity":
		return m.Label("editor.validation.terrainMesh", d.Format)
	case "match Minimum and Maximum on all participants in terrain volume %q":
		if len(a) != 1 {
			break
		}
		return m.FormatLabel("editor.validation.volumeRange", "match Minimum and Maximum on all participants in terrain volume {volume}", localization.Args{"volume": fmt.Sprintf("%q", a[0])})
	case "texture slot %d is already bound":
		if len(a) != 1 {
			break
		}
		return m.FormatLabel("editor.validation.slotBound", "texture slot {slot} is already bound", localization.Args{"slot": a[0]})
	case "match material vtMin and vtMax to the bounds of terrain volume %q":
		if len(a) != 1 {
			break
		}
		return m.FormatLabel("editor.validation.volumeBounds", "match material vtMin and vtMax to the bounds of terrain volume {volume}", localization.Args{"volume": fmt.Sprintf("%q", a[0])})
	case "choose a Mesh Terrain Receiver material: %w":
		if len(a) != 1 {
			break
		}
		cause, ok := a[0].(error)
		if !ok {
			break
		}
		nested := v.detail(cause)
		return m.FormatLabel("editor.validation.chooseReceiver", "choose a Mesh Terrain Receiver material: {error}", localization.Args{"error": nested})
	case "terrain receiver requires %s with %s filtering in slot %d":
		if len(a) != 3 {
			break
		}
		return m.FormatLabel("editor.validation.receiverFilter", "terrain receiver requires {name} with {filter} filtering in slot {slot}", localization.Args{"name": a[0], "filter": a[1], "slot": a[2]})
	case "linked RVT receiver needs a connected RVT Sample node or the rvt-receiver preset":
		return m.Label("editor.validation.receiverNode", d.Format)
	case "terrain receiver requires vtMin and vtMax vector parameters":
		return m.Label("editor.validation.receiverVectors", d.Format)
	case "open terrain material %q in Material Studio: %w":
		if len(a) != 2 {
			break
		}
		cause, ok := a[1].(error)
		if !ok {
			break
		}
		nested := v.detail(cause)
		return m.FormatLabel("editor.validation.terrainOpen", "open terrain material {id} in Material Studio: {error}", localization.Args{"id": fmt.Sprintf("%q", a[0]), "error": nested})
	case "a camera effect cannot shade terrain":
		return m.Label("editor.validation.terrainCamera", d.Format)
	case "terrain runtime virtual texture: %w":
		if len(a) != 1 {
			break
		}
		cause, ok := a[0].(error)
		if !ok {
			break
		}
		nested := v.detail(cause)
		return m.FormatLabel("editor.validation.terrainRVT", "terrain runtime virtual texture: {error}", localization.Args{"error": nested})
	case "terrain weight maps require a Material Studio surface with %d data texture slots: %w":
		if len(a) != 2 {
			break
		}
		cause, ok := a[1].(error)
		if !ok {
			break
		}
		nested := v.detail(cause)
		return m.FormatLabel("editor.validation.weightMap", "terrain weight maps require a Material Studio surface with {slots} data texture slots: {error}", localization.Args{"slots": a[0], "error": nested})
	case "terrain weight page %d needs the sampled data texture atlas%d at slot %d in Material Studio":
		if len(a) != 3 {
			break
		}
		return m.FormatLabel("editor.validation.weightPage", "terrain weight page {page} needs the sampled data texture atlas{atlas} at slot {slot} in Material Studio", localization.Args{"page": a[0], "atlas": a[1], "slot": a[2]})
	}
	return err.Error()
}
