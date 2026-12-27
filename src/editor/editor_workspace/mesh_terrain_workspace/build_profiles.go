package mesh_terrain_workspace

import (
	"strings"
)

var profileFields = []field{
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
	list := w.session.Doc.Profiles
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
		if w.preview != nil {
			w.status("Finish the preview before editing build profiles.")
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
