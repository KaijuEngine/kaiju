//go:build !js

package content_archive

import "os"

func openPlatformArchive(path string, key []byte) (*Archive, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	archive, err := openArchive(file, info.Size(), key)
	if err != nil {
		file.Close()
	}
	return archive, err
}
