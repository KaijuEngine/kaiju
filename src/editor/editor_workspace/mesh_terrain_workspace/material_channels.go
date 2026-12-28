package mesh_terrain_workspace

// TerrainMaterialChannels is a cheap read of the current accepted profile.
// The Materials palette refreshes on open and should not copy the geometry.
func (w *Workspace) TerrainMaterialChannels() []string {
	if w.session == nil {
		return nil
	}
	return w.session.Doc.BuildProfile().ChannelNames()
}
