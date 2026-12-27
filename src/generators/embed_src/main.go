/******************************************************************************/
/* main.go                                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"kaijuengine.com/internal/sdkfiles"
)

var storeExts = map[string]bool{
	".zip":  true,
	".png":  true,
	".jpg":  true,
	".jpeg": true,
	".webp": true,
	".ogg":  true,
	".mp3":  true,
	".flac": true,
	".gz":   true,
	".br":   true,
	".zst":  true,
}

func skipRootEntry(name string) bool {
	if strings.EqualFold(filepath.Ext(name), ".exe") {
		return true
	}
	switch name {
	case "kaijuengine.com", "kaiju", "kaiju-linux", "kaiju-macos":
		return true
	}
	return false
}

func main() {
	dir := flag.String("dir", ".", "root source directory to archive")
	out := flag.String("out", "src.zip", "output zip archive path")
	flag.Parse()

	start := time.Now()
	absDir, err := filepath.Abs(*dir)
	if err != nil {
		fatalf("resolve dir: %v", err)
	}
	absOut, err := filepath.Abs(*out)
	if err != nil {
		fatalf("resolve out: %v", err)
	}
	tmpPath := absOut + ".tmp"

	f, err := os.Create(tmpPath)
	if err != nil {
		fatalf("create %s: %v", tmpPath, err)
	}

	zw := zip.NewWriter(f)
	runtimeHash := sha256.New()
	var fileCount int
	var rawBytes int64

	walkErr := filepath.WalkDir(absDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == absDir {
			return nil
		}
		base := d.Name()
		// Match Go's //go:embed * behavior: skip leading '.' and '_' entries.
		if strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if path == absOut || path == tmpPath {
			return nil
		}
		rel, err := filepath.Rel(absDir, path)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		if !strings.Contains(relSlash, "/") && !d.IsDir() && skipRootEntry(base) {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}

		info, err := d.Info()
		if err != nil {
			return err
		}
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		hdr.Name = relSlash
		if storeExts[strings.ToLower(filepath.Ext(base))] {
			hdr.Method = zip.Store
		} else {
			hdr.Method = zip.Deflate
		}

		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		// WalkDir uses the same lexical order as the SDK exporter. Hash
		// exactly the bytes written to the archive, without a second read.
		if !sdkfiles.SkipSource(relSlash, false) {
			sdkfiles.WriteHeader(runtimeHash, relSlash, info.Size())
			w = io.MultiWriter(w, runtimeHash)
		}
		n, copyErr := io.Copy(w, in)
		closeErr := in.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if n != info.Size() {
			return fmt.Errorf("%s changed size while archiving", relSlash)
		}
		fileCount++
		rawBytes += n
		return nil
	})

	if walkErr != nil {
		zw.Close()
		f.Close()
		os.Remove(tmpPath)
		fatalf("walk %s: %v", absDir, walkErr)
	}
	if err := zw.SetComment(sdkfiles.RuntimePinPrefix + hex.EncodeToString(runtimeHash.Sum(nil))); err != nil {
		f.Close()
		os.Remove(tmpPath)
		fatalf("set runtime SDK pin: %v", err)
	}
	if err := zw.Close(); err != nil {
		f.Close()
		os.Remove(tmpPath)
		fatalf("close zip: %v", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmpPath)
		fatalf("close file: %v", err)
	}
	if err := os.Rename(tmpPath, absOut); err != nil {
		os.Remove(tmpPath)
		fatalf("rename %s -> %s: %v", tmpPath, absOut, err)
	}

	outInfo, err := os.Stat(absOut)
	if err != nil {
		fatalf("stat %s: %v", absOut, err)
	}
	fmt.Printf("Wrote %s: %d files (%.2f MiB -> %.2f MiB) in %s\n",
		*out,
		fileCount,
		float64(rawBytes)/(1024*1024),
		float64(outInfo.Size())/(1024*1024),
		time.Since(start).Round(time.Millisecond),
	)
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "embed_src: "+format+"\n", args...)
	os.Exit(1)
}
