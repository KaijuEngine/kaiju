/******************************************************************************/
/* zip_engine_fs.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package project_file_system

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"strings"

	"kaijuengine.com/internal/sdkfiles"
)

// ZipEngineFS adapts an in-memory zip archive to EngineFileSystemInterface.
type ZipEngineFS struct {
	r *zip.Reader
}

func NewZipEngineFS(data []byte) (ZipEngineFS, error) {
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return ZipEngineFS{}, err
	}
	return ZipEngineFS{r: r}, nil
}

func (z ZipEngineFS) runtimePin() string {
	pin, ok := strings.CutPrefix(z.r.Comment, sdkfiles.RuntimePinPrefix)
	if !ok {
		return ""
	}
	return pin
}

func (z ZipEngineFS) Open(name string) (fs.File, error) {
	return z.r.Open(name)
}

func (z ZipEngineFS) ReadDir(name string) ([]fs.DirEntry, error) {
	return fs.ReadDir(z.r, name)
}

func (z ZipEngineFS) ReadFile(name string) ([]byte, error) {
	return fs.ReadFile(z.r, name)
}
