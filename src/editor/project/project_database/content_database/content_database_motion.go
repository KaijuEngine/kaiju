package content_database

import (
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/motion/motiondoc"
)

// Motion source is the runtime asset. Only the manifest owns its Content ID,
// independent of the local identities of shapes and tracks.
type Motion struct{}

func init()                       { addCategory(Motion{}) }
func (Motion) TypeName() string   { return "Motion" }
func (Motion) ExtNames() []string { return []string{".kmotion"} }

func validateMotion(data []byte) error {
	textures, motions, err := motiondoc.References(data)
	if err != nil {
		return err
	}
	return validateReferences(append(textures, motions...))
}

func (Motion) Import(src string, _ *project_file_system.FileSystem) (ProcessedImport, error) {
	result, err := pathToTextData(src)
	if err == nil {
		err = validateMotion(result.Variants[0].Data)
	}
	return result, err
}
