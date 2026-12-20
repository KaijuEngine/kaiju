package filesystem

import "syscall"

// MoveFileW fails when the destination already exists. os.Rename replaces it.
func publishNewFile(tmp, path string) error { return syscall.Rename(tmp, path) }
