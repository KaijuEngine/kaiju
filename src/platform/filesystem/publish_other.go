//go:build !windows && !android

package filesystem

import "os"

// Link publishes the complete same-directory temporary file exclusively.
// The caller unlinks the temporary name on return.
func publishNewFile(tmp, path string) error { return os.Link(tmp, path) }
