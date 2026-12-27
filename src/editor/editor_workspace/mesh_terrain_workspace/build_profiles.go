package mesh_terrain_workspace

import (
	"strings"
)

var profileFields = []field{
	{ID: "docHLODDistance", Label: "HLOD distance", Kind: "number", Help: "Switch distant sections to a shared proxy at this distance. Use zero to disable. Keep below the stream distance when it is enabled."},
	{ID: "docHLODCellSize", Label: "HLOD cell size", Kind: "number", Help: "Group nearby sections into a proxy on a terrain-local XZ grid. Zero chooses the grouping automatically."},
	{ID: "docHLODEdgeLength", Label: "HLOD edge length", Kind: "number", Help: "Target edge length for proxy simplification in terrain units. Larger values reduce detail. Zero chooses the length automatically."},
	{ID: "docStreamDistance", Label: "Stream distance", Kind: "number", Help: "Load a section drawing within this camera distance of its bounding sphere. Zero loads all. Collision stays active."},
	{ID: "docCollisionSurfaces", Label: "Physics surfaces", Kind: "text", Help: "Map up to four names from RGBA weights or weight textures to surface ID, friction, bounce and optional minimum weight. Example rock:1:0.8:0,ice:2:0.1:0:0.4. The strongest eligible face weight wins."},
	{ID: "docTextureChannels", Label: "Weight textures", Kind: "text", Help: "Up to 24 comma-separated names. Each four channels fill one linear RGBA texture, starting at material slot 0. Use UV0 and a data texture in Material Studio."},
	{ID: "docChannelTexelWidth", Label: "Weight texel size", Kind: "number", Help: "Terrain units per texel. Zero uses the default size."},
	{ID: "docGridSize", Label: "Cell size", Kind: "number", Help: "Group output triangles by their center in a terrain-local XZ grid before applying the section face budget. Zero disables the grid."},
	{ID: "docOutputChannels", Label: "RGBA weights", Kind: "text", Help: "Comma-separated weight channel names for compiled vertex color. Leave a component empty to preserve the original value, for example grass,,rock."},
}

func (w *Workspace) showProfiles() {
	w.highlight("profileToggle", w.profileOpen)
	w.show("buildProfilePanel", w.profileOpen, "group")
	if !w.profileOpen {
		return
	}
	w.fillFields(profileFields, &w.session.Doc)
	w.el("definitionName").UI.ToInput().SetTextWithoutEvent(w.session.Doc.Definition)
	w.show("linkedDefinition", w.session.Doc.Definition != "", "propertyRow")
	pairs := []string{}
	for _, v := range w.session.Doc.Variants {
		pairs = append(pairs, v.Target+" → "+v.Profile)
	}
	w.show("targetAssignments", len(pairs) > 0, "hint")
	w.label("targetAssignments", strings.Join(pairs, ", "))
	list := w.session.Doc.Profiles
	w.show("targetControls", len(list) > 0, "group")
	picker := w.el("profileList").UI.ToSelect()
	picker.ClearOptions()
	w.show("profilePicker", len(list) > 0, "propertyRow")
	w.show("profileActions", len(list) > 0, "propertyRow")
	pos := 0
	for i, p := range list {
		picker.AddOption(p.Name, p.Name)
		if strings.EqualFold(w.profileName, p.Name) {
			pos = i
		}
	}
	w.profileName = ""
	if len(list) > 0 {
		w.profileName = list[pos].Name
		picker.PickOptionWithoutEvent(pos)
	}
	w.el("profileName").UI.ToInput().SetTextWithoutEvent(w.profileName)
}
func (w *Workspace) profileControl(action string) {
	switch action {
	case "toggle":
		w.profileOpen = !w.profileOpen
		w.showProfiles()
	case "select":
		w.profileName = w.el("profileList").UI.ToSelect().Value()
		w.showProfiles()
	default:
		if w.preview != nil || w.proposal != nil || w.session.Stroking() {
			w.status("Finish the preview before editing build profiles.")
			return
		}
		switch action {
		case "map", "unmap", "resolve":
			target := w.el("buildTarget").UI.ToInput().Text()
			if action == "resolve" {
				w.profileName = w.session.Doc.ResolveVariant(target).Name
			}
			w.outcome(w.session.EditVariant(action, target, w.profileName), "Build target updated.")
			return
		case "saveDefinition", "bind", "refresh", "unlink":
			name := strings.TrimSpace(w.el("definitionName").UI.ToInput().Text())
			var err error
			switch action {
			case "saveDefinition":
				err = w.session.SaveDefinition(w.ed.ProjectFileSystem().Root, name)
			case "bind":
				err = w.session.BindDefinition(w.ed.ProjectFileSystem().Root, name)
			case "refresh":
				err = w.session.RefreshDefinition(w.ed.ProjectFileSystem().Root)
			case "unlink":
				err = w.session.UnbindDefinition()
			}
			w.outcome(err, "Definition updated. Save the terrain to keep its local settings.")
			return
		}
		target := w.profileName
		if action == "add" {
			target = w.el("profileName").UI.ToInput().Text()
		}
		err := w.session.EditBuildProfile(action, target)
		if err == nil {
			w.profileName = strings.TrimSpace(target)
		}
		w.outcome(err, "Build profiles updated.")
	}
}
