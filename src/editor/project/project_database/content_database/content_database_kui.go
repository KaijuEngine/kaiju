package content_database

import "kaijuengine.com/editor/project/project_file_system"

func init() { addCategory(Kui{}) }

// Kui is a native UI Studio screen or component. Keep the original source
// byte-for-byte so the runtime and visual tools share a single document.
type Kui struct{}

func (Kui) TypeName() string   { return "Kui" }
func (Kui) ExtNames() []string { return []string{".kui"} }
func (Kui) Import(src string, _ *project_file_system.FileSystem) (ProcessedImport, error) {
	return pathToTextData(src)
}
