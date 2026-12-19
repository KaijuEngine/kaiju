package content_database

import (
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/systems/animation"
)

// Animation is an editable clip. The source is also the runtime product.
type Animation struct{}

func init()                          { addCategory(Animation{}) }
func (Animation) TypeName() string   { return "Animation" }
func (Animation) ExtNames() []string { return []string{".kanim"} }
func validateAnimation(data []byte) error {
	_, err := animation.Decode(data)
	return err
}

func (Animation) Import(src string, _ *project_file_system.FileSystem) (ProcessedImport, error) {
	result, err := pathToTextData(src)
	if err == nil {
		err = validateAnimation(result.Variants[0].Data)
	}
	return result, err
}
