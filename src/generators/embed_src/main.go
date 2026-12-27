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
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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

func main() {
	dir := flag.String("dir", ".", "root source directory to archive")
	out := flag.String("out", "", "write a standalone source archive instead of building")
	tags := flag.String("tags", "editor", "Go build tags for the packaged editor")
	flag.Parse()

	if *out != "" && flag.NArg() == 0 {
		if err := writeArchive(*dir, *out); err != nil {
			fatalf("%v", err)
		}
		return
	}
	if *out != "" || *dir != "." || (flag.Arg(0) != "build" && flag.Arg(0) != "test") {
		fatalf("usage: go run ./generators/embed_src [-tags=debug,editor] build [go build flags] .")
	}
	if err := runPacked(*tags, flag.Args()); err != nil {
		fatalf("%v", err)
	}
}

// Keep the archive private to this invocation. A Go overlay makes it an
// input to the compiler without leaving a reusable file in the checkout.
func runPacked(tags string, args []string) error {
	tmp, err := os.MkdirTemp("", "kaiju-build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	archive := filepath.Join(tmp, "src.zip")
	if err := writeArchive(".", archive); err != nil {
		return err
	}
	data, err := json.Marshal(struct{ Replace map[string]string }{
		Replace: map[string]string{"kaiju-build.zip": archive},
	})
	if err != nil {
		return err
	}
	overlay := filepath.Join(tmp, "overlay.json")
	if err := os.WriteFile(overlay, data, 0600); err != nil {
		return err
	}
	goArgs := []string{args[0], "-overlay=" + overlay, "-tags=" + tags + ",kaiju_packed"}
	cmd := exec.Command("go", append(goArgs, args[1:]...)...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

// Ask Go for the ordinary editor's inputs so both forms ship the same
// files, including assets and platform-specific sources for offline SDKs.
func sourceFiles(dir string) ([]string, error) {
	cmd := exec.Command("go", "list", "-tags=editor", "-json=EmbedFiles", ".")
	cmd.Dir, cmd.Stderr = dir, os.Stderr
	data, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var pkg struct{ EmbedFiles []string }
	if err := json.Unmarshal(data, &pkg); err != nil {
		return nil, err
	}
	if !slices.Contains(pkg.EmbedFiles, "go.mod") || slices.Contains(pkg.EmbedFiles, "src.zip") {
		return nil, fmt.Errorf("invalid editor source list in %s: expected go.mod and no src.zip", dir)
	}
	// Match fs.WalkDir's component-wise order for SDK pins. For example,
	// engine/host.go precedes engine.go even though '.' sorts before '/'.
	slices.SortFunc(pkg.EmbedFiles, func(a, b string) int {
		return strings.Compare(strings.ReplaceAll(a, "/", "\x00"), strings.ReplaceAll(b, "/", "\x00"))
	})
	return pkg.EmbedFiles, nil
}

func writeArchive(dir, out string) error {
	start := time.Now()
	files, err := sourceFiles(dir)
	if err != nil {
		return err
	}
	tmpPath := out + ".tmp"
	f, err := os.Create(tmpPath)
	if err != nil {
		return err
	}
	defer os.Remove(tmpPath)

	zw := zip.NewWriter(f)
	runtimeHash := sha256.New()
	var rawBytes int64
	add := func(relSlash string) error {
		path := filepath.Join(dir, relSlash)
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		hdr.Name = relSlash
		if storeExts[strings.ToLower(filepath.Ext(path))] {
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
		// Hash exactly the bytes written to the archive, without a second read.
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
		rawBytes += n
		return nil
	}
	for _, name := range files {
		if err := add(name); err != nil {
			zw.Close()
			f.Close()
			return fmt.Errorf("archive %s: %w", name, err)
		}
	}
	if err := zw.SetComment(sdkfiles.RuntimePinPrefix + hex.EncodeToString(runtimeHash.Sum(nil))); err != nil {
		f.Close()
		return fmt.Errorf("set runtime SDK pin: %w", err)
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return fmt.Errorf("close zip: %w", err)
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, out); err != nil {
		return err
	}

	outInfo, err := os.Stat(out)
	if err != nil {
		return err
	}
	fmt.Printf("Wrote %s: %d files (%.2f MiB -> %.2f MiB) in %s\n",
		out,
		len(files),
		float64(rawBytes)/(1024*1024),
		float64(outInfo.Size())/(1024*1024),
		time.Since(start).Round(time.Millisecond),
	)
	return nil
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "embed_src: "+format+"\n", args...)
	os.Exit(1)
}
