package project_file_system

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// sdkVerification is a local shortcut for an immutable managed installation.
// The actual SDK version still covers the complete file contents. A metadata
// match cannot detect edits that preserve both size and modification time.
type sdkVerification string

func sdkStamp(root, version string) (sdkVerification, error) {
	h := sha256.New()
	fmt.Fprintf(h, "sdk-metadata-v1:%s:", version)
	err := fs.WalkDir(os.DirFS(root), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("unsupported SDK file %s", name)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%d:%s:%d:%d:%d;", len(name), name, info.Size(), info.ModTime().UnixNano(), info.Mode())
		return nil
	})
	if err != nil {
		return "", err
	}
	return sdkVerification(hex.EncodeToString(h.Sum(nil))), nil
}

// Keep the cache local even for a shared KAIJU_SDK_ROOT. Never add files to
// the pinned tree or trust a stamp distributed with a copied SDK.
func sdkStampPath(root string) string {
	cache, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	key := sha256.Sum256([]byte(root))
	return filepath.Join(cache, "Kaiju", "SDKVerification", hex.EncodeToString(key[:]))
}

func (stamp sdkVerification) matches(root string) bool {
	data, err := os.ReadFile(sdkStampPath(root))
	return err == nil && string(data) == string(stamp)
}

// A failed cache write only costs a full check next time. Publish with
// rename so concurrent editors never see a partially written stamp.
func (stamp sdkVerification) save(root string) {
	path := sdkStampPath(root)
	if path == "" || os.MkdirAll(filepath.Dir(path), 0700) != nil {
		return
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".verify-*")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(string(stamp))
	if closeErr := f.Close(); err == nil && closeErr == nil {
		_ = os.Rename(f.Name(), path)
	}
}
