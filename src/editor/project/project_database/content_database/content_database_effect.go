package content_database

import "kaijuengine.com/editor/project/project_file_system"

type Effect struct{}

func init()                       { addCategory(Effect{}) }
func (Effect) TypeName() string   { return "Effect" }
func (Effect) ExtNames() []string { return []string{".vfx"} }
func (Effect) Import(src string, _ *project_file_system.FileSystem) (ProcessedImport, error) {
	result, err := pathToTextData(src)
	if err == nil {
		err = validateImport(src, result.Variants[0].Data)
	}
	if err != nil {
		return ProcessedImport{}, err
	}
	return result, nil
}
