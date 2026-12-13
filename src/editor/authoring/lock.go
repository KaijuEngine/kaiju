package authoring

import (
	"fmt"
	"os"

	pfs "kaijuengine.com/editor/project/project_file_system"
)

// AcquireEditorLock excludes headless writers for the interactive project's
// lifetime. A crash releases the kernel lock. Keep the file in place so
// concurrent callers always lock the same inode.
func AcquireEditorLock(root string) (release func(), err error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return acquireLock(r)
}

func acquireLock(root *os.Root) (func(), error) {
	if err := root.MkdirAll(pfs.EditorCache, 0755); err != nil {
		return nil, err
	}
	file, err := root.OpenFile(pfs.EditorCache+"/authoring.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := lockFile(file); err != nil {
		file.Close()
		return nil, fmt.Errorf("project is busy, attach to the open editor or retry: %w", err)
	}
	return func() { file.Close() }, nil
}
