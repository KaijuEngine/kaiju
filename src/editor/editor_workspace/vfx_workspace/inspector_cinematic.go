package vfx_workspace

import (
	"cmp"

	"kaijuengine.com/editor/editor_overlay/content_selector"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/vfx"
)

// Keep dependent fields in the same undo step as the action that hides them.
func syncCinematic(a *vfx.Appearance) {
	c := &a.Cinematic
	if !a.SupportsCinematic() {
		*c = vfx.Cinematic{}
		return
	}
	if a.Shape != "smoke" {
		c.Volume = false
	}
	if !c.Volume {
		c.Density, c.Voxels = 0, 0
	}
	if c.Volume || a.Shape == "distortion" {
		c.Pattern = ""
	}
	if c.Pattern == "" {
		c.Frequency = 0
	}
	if a.Shape == "distortion" {
		c.Lighting, c.Fresnel, c.Edge = "", 0, 0
	}
	if c.Erosion == 0 {
		c.Edge = 0
	}
	if c.Lighting == "sixWay" && (a.Shape == "mesh" || c.Volume) {
		c.Lighting = "lit"
	}
	if c.Lighting != "sixWay" {
		c.Positive, c.Negative = "", ""
	}
	if c.Lighting == "" || c.Lighting == "unlit" {
		c.Scattering, c.Shadow = 0, 0
	}
	if !allowsNormalMap(*a) {
		c.Normal = ""
	}
}

func allowsNormalMap(a vfx.Appearance) bool {
	c := a.Cinematic
	return !c.Volume && c.Lighting != "sixWay" && (a.Shape == "distortion" || c.Lighting == "lit" || c.Fresnel != 0)
}

func (w *Workspace) refreshCinematic(a vfx.Appearance) {
	w.fx("Cinematic").UI.SetVisibility(a.SupportsCinematic())
	if !a.SupportsCinematic() {
		return
	}
	c := a.Cinematic
	distortion := a.Shape == "distortion"
	w.fx("LightingRow").UI.SetVisibility(!distortion)
	w.fx("VolumeRow").UI.SetVisibility(a.Shape == "smoke")
	w.fx("DensityRow").UI.SetVisibility(c.Volume)
	_, builtin := vfx.BuiltinTexture(a.Texture)
	w.fx("VoxelsRow").UI.SetVisibility(c.Volume && a.Texture != "" && !builtin)
	w.fx("PatternRow").UI.SetVisibility(!distortion && !c.Volume)
	w.fx("PatternFrequencyRow").UI.SetVisibility(c.Pattern != "")
	w.fx("ScatteringFields").UI.SetVisibility(c.Lighting == "lit" || c.Lighting == "sixWay")
	w.fx("EdgeRow").UI.SetVisibility(!distortion && c.Erosion > 0)
	w.fx("FresnelRow").UI.SetVisibility(!distortion)
	w.fx("NormalMapRow").UI.SetVisibility(allowsNormalMap(a))
	w.fx("SixWayFields").UI.SetVisibility(c.Lighting == "sixWay")
	for _, m := range [...]struct{ button, id string }{
		{"NormalMap", c.Normal}, {"Positive", c.Positive}, {"Negative", c.Negative},
	} {
		btn := w.fx(m.button)
		btn.InnerLabel().SetText(cmp.Or(m.id, w.Host.Messages.Label("editor.vfx.chooseTexture", "Choose texture")))
		btn.SetAttribute("title", cmp.Or(m.id, w.Host.Messages.Label("editor.vfx.help.chooseAProjectTexture", "Choose a project texture")))
	}
}

func (w *Workspace) chooseMap(prompt string, selected func(string)) {
	w.message(prompt)
	w.ed.BlurInterface()
	cancel := func() {
		w.ed.FocusInterface()
		w.refreshInspector()
		w.message(w.Host.Messages.Label("editor.vfx.textureSelectionCanceled", "Texture selection canceled"))
	}
	_, err := content_selector.Show(w.ed, "Texture", func(id string) {
		w.ed.FocusInterface()
		selected(id)
	}, cancel)
	if err != nil {
		cancel()
		w.fail(err)
	}
}

// Never publish half a pair. Canceling either dialog keeps the original layer.
func (w *Workspace) pickSixWay() {
	l := w.inspectedLayer()
	if l.Appearance.Cinematic.Volume || l.Appearance.Shape == "mesh" {
		w.refreshInspector()
		w.message(w.Host.Messages.Label("editor.vfx.sixWayMapsRequireABillboard", "Six-way maps require a billboard. Turn off volume or switch from mesh."))
		return
	}
	w.chooseMap(w.Host.Messages.Label("editor.vfx.status.selectPositive", "Choose the positive XYZ lighting map"), func(positive string) {
		if positive == "" {
			w.refreshInspector()
			w.message(w.Host.Messages.Label("editor.vfx.sixWayLightingRequiresBothMaps", "Six-way lighting requires both maps"))
			return
		}
		w.chooseMap(w.Host.Messages.Label("editor.vfx.status.selectNegative", "Choose the negative XYZ lighting map"), func(negative string) {
			if negative == "" {
				w.refreshInspector()
				w.message(w.Host.Messages.Label("editor.vfx.sixWayLightingRequiresBothMaps", "Six-way lighting requires both maps"))
				return
			}
			w.editLayer(func(l *vfx.Layer) {
				c := &l.Appearance.Cinematic
				c.Lighting, c.Positive, c.Negative, c.Normal = "sixWay", positive, negative, ""
			})
		})
	})
}

func (w *Workspace) pickCinematicMap(e *document.Element) {
	name := e.Attribute("id")
	w.chooseMap(w.Host.Messages.Label("editor.vfx.status.selectTexture", "Choose a texture or None to clear"), func(id string) {
		w.editLayer(func(l *vfx.Layer) {
			c := &l.Appearance.Cinematic
			switch name {
			case "fxNormalMap":
				c.Normal = id
			case "fxPositive", "fxNegative":
				if id == "" {
					c.Lighting, c.Positive, c.Negative = "lit", "", ""
				} else if name == "fxPositive" {
					c.Positive = id
				} else {
					c.Negative = id
				}
			}
		})
	})
}
