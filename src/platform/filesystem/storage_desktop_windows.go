// Copyright (c) 2015-present Brent Farris. MIT License.

package filesystem

import (
	"os"
	"path/filepath"

	"kaijuengine.com/build"
)

func gameDirectory() (string, error) {
	appdata, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(appdata, "../Local", build.CompanyDirName, build.Title.AsFilePathString()), nil
}
