/******************************************************************************/
/* project_title_writer.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package project

import (
	"fmt"
	"os"

	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/platform/profiler/tracing"
)

const nameSetCodeTitleFileContentFormat = `package build

const Title = GameTitle(%q)
const ArchiveEncryptionKey = %q
`

func (p *Project) writeProjectTitle() error {
	defer tracing.NewRegion("Project.writeProjectTitle").End()
	err := p.fileSystem.WriteFile(project_file_system.ProjectCodeGameTitle,
		[]byte(fmt.Sprintf(nameSetCodeTitleFileContentFormat,
			p.Settings.Name, p.Settings.ArchiveEncryptionKey)), os.ModePerm)
	if err != nil {
		return fmt.Errorf("write project title: %w", err)
	}
	return nil
}
