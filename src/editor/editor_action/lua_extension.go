package editor_action

// LuaExtensionID is independent of the display name, which can change on reload.
func LuaExtensionID(id string) ActionID { return ActionID("lua.extension." + id) }

// OpenLuaExtension routes editor controls through the same action as the palette.
// Resolve it at click time, so an old menu cannot run a removed definition.
func (s *Service) OpenLuaExtension(id string) Result {
	return s.Run(Request{ID: LuaExtensionID(id), Source: SourceMenu})
}
