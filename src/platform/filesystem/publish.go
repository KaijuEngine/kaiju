package filesystem

// PublishNewFile publishes a completed temporary file without overwriting
// an existing destination. Both paths should be in the same directory.
// The caller must still arrange removal of the temporary name. Android
// and Windows may consume it on success, while other systems use a link.
func PublishNewFile(tmp, path string) error {
	return publishNewFile(tmp, path)
}
