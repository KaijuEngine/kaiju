package rendering

import "kaijuengine.com/matrix"

// PreviewTransform redirects just the render instances, including linked
// shadow passes. The entity, physics and Stage serialization remain untouched.
// Call the returned restore function on the host thread before changing scenes.
func PreviewTransform(draw DrawInstance, pose *matrix.Transform, hidden bool) func() {
	b := draw.Base()
	original, disabled := b.transform, b.deactivated
	var bind func(*ShaderDataBase, *matrix.Transform)
	bind = func(d *ShaderDataBase, t *matrix.Transform) {
		d.setTransform(t)
		for _, s := range d.shadows {
			bind(s.Base(), t)
		}
	}
	if hidden {
		draw.Deactivate()
	} else {
		bind(b, pose)
	}
	return func() {
		if draw.IsDestroyed() {
			return
		}
		if hidden {
			if !disabled {
				draw.Activate()
			}
		} else {
			bind(b, original)
		}
	}
}
