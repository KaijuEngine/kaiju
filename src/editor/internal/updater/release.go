// Package updater handles portable editor releases. It must also build in the
// recovery process, without importing the engine or native editor plugins.
package updater

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Set by nightly packaging and carried through native plugin recompiles.
// The project compatibility version is intentionally independent.
var Tag, Revision, PublicKeys, LocalSources string

const (
	Protocol     = 1
	Repository   = "https://github.com/KaijuEngine/kaiju/releases"
	Payload      = "editor/internal/updater/helper.bin"
	packageLimit = 2 << 30
)

type Asset struct {
	Name, OS, Arch, SHA256 string
	Size                   int64
}

type Manifest struct {
	Protocol      int
	Tag, Revision string
	Assets        []Asset
}

type Release struct {
	Tag   string
	Asset Asset
}

func Digest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func validDigest(s string) bool {
	_, err := hex.DecodeString(s)
	return len(s) == 64 && err == nil
}

// Multiple releases may be published on the same day. Compare their indices
// numerically, including when the index crosses from 9 to 10.
func number(tag string) int64 {
	date, index, ok := strings.Cut(strings.TrimSuffix(tag, "-nightly"), ".")
	if !ok || !strings.HasSuffix(tag, "-nightly") || len(date) != 2 {
		return 0
	}
	parts := strings.Split(index, ".")
	if len(parts) != 3 {
		return 0
	}
	day, err := time.Parse("06.01.02", date+"."+parts[0]+"."+parts[1])
	n, e := strconv.ParseUint(parts[2], 10, 20)
	if err != nil || e != nil || n == 0 || strconv.FormatUint(n, 10) != parts[2] {
		return 0
	}
	return (day.Unix()/86400)<<20 + int64(n)
}

func keys(raw string) []ed25519.PublicKey {
	var out []ed25519.PublicKey
	for _, s := range strings.Split(raw, ",") {
		k, err := base64.StdEncoding.DecodeString(s)
		if err == nil && len(k) == ed25519.PublicKeySize {
			out = append(out, k)
		}
	}
	return out
}

func Enabled() bool { return number(Tag) > 0 && len(keys(PublicKeys)) > 0 }

func Verify(data, sig []byte, tag, trusted string) (Manifest, error) {
	var m Manifest
	if !slices.ContainsFunc(keys(trusted), func(k ed25519.PublicKey) bool { return ed25519.Verify(k, data, sig) }) {
		return m, errors.New("invalid nightly signature")
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return m, err
	}
	if m.Tag != tag || number(tag) == 0 || m.Protocol != Protocol || m.Revision == "" || len(m.Assets) == 0 {
		return m, errors.New("incompatible nightly manifest")
	}
	seen := map[string]bool{}
	for _, a := range m.Assets {
		name := map[string]string{"windows": "kaiju.exe", "linux": "kaiju-linux", "darwin": "kaiju-macos"}[a.OS]
		if name == "" || a.Name != name || seen[a.Name] || a.Arch == "" || !validDigest(a.SHA256) || a.Size <= 0 || a.Size > packageLimit {
			return m, errors.New("invalid nightly asset")
		}
		seen[a.Name] = true
	}
	return m, nil
}

type Feed struct {
	client                 *http.Client
	api, releases, trusted string
}

func trustedURL(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	switch u.Hostname() {
	case "api.github.com", "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
		return true
	}
	return false
}

func GitHub() Feed {
	return Feed{&http.Client{Timeout: 15 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 5 || !trustedURL(req.URL) {
			return errors.New("unexpected release redirect")
		}
		return nil
	}}, "https://api.github.com/repos/KaijuEngine/kaiju/releases", Repository, PublicKeys}
}

func (f Feed) get(ctx context.Context, path string, w io.Writer, limit int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "KaijuEditor-nightly")
	resp, err := f.client.Do(req)
	if err != nil {
		return fmt.Errorf("contacting release service: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("release service returned %s", resp.Status)
	}
	n, err := io.Copy(w, io.LimitReader(resp.Body, limit+1))
	if err == nil && n > limit {
		return errors.New("release response too large")
	}
	return err
}

func (f Feed) read(ctx context.Context, path string, limit int64) ([]byte, error) {
	var buf strings.Builder
	err := f.get(ctx, path, &buf, limit)
	return []byte(buf.String()), err
}

func (f Feed) asset(tag, name string) string { return f.releases + "/download/" + tag + "/" + name }

type listing struct {
	Tag               string `json:"tag_name"`
	Draft, Prerelease bool
	Assets            []struct{ Name string }
}

var ErrNoTarget = errors.New("no newer nightly was published for this operating system and CPU")

// GitHub's latest endpoint omits prereleases. Old unsigned releases are
// ignored, but a published manifest must verify even if our target is absent.
func (f Feed) Check(ctx context.Context, installed string) (*Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	var all []listing
	for page := 1; page <= 10; page++ {
		data, err := f.read(ctx, fmt.Sprintf("%s?per_page=30&page=%d", f.api, page), 4<<20)
		if err != nil {
			return nil, err
		}
		var items []listing
		if err = json.Unmarshal(data, &items); err != nil {
			return nil, err
		}
		all = append(all, items...)
		if len(items) < 30 {
			break
		}
	}
	slices.SortFunc(all, func(a, b listing) int { return cmp.Compare(number(b.Tag), number(a.Tag)) })
	newer := false
	for _, r := range all {
		if r.Draft || !r.Prerelease || number(r.Tag) <= number(installed) {
			continue
		}
		newer = true
		listed := map[string]bool{}
		for _, a := range r.Assets {
			listed[a.Name] = true
		}
		if !listed["nightly.json"] && !listed["nightly.sig"] {
			continue
		}
		data, err := f.read(ctx, f.asset(r.Tag, "nightly.json"), 16384)
		if err != nil {
			return nil, err
		}
		sig, err := f.read(ctx, f.asset(r.Tag, "nightly.sig"), 64)
		if err != nil {
			return nil, err
		}
		m, err := Verify(data, sig, r.Tag, f.trusted)
		if err != nil {
			return nil, err
		}
		for _, a := range m.Assets {
			if a.OS == runtime.GOOS && a.Arch == runtime.GOARCH {
				if !listed[a.Name] {
					return nil, errors.New("nightly publication incomplete")
				}
				return &Release{r.Tag, a}, nil
			}
		}
	}
	if newer {
		return nil, ErrNoTarget
	}
	return nil, nil
}

func (f Feed) Download(ctx context.Context, r Release, path string) error {
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() {
		if out != nil {
			out.Close()
			os.Remove(path)
		}
	}()
	h := sha256.New()
	if err = f.get(ctx, f.asset(r.Tag, r.Asset.Name), io.MultiWriter(out, h), r.Asset.Size); err != nil {
		return err
	}
	st, err := out.Stat()
	if err != nil {
		return err
	}
	if st.Size() != r.Asset.Size || hex.EncodeToString(h.Sum(nil)) != r.Asset.SHA256 {
		return errors.New("nightly checksum or length mismatch")
	}
	if err = out.Chmod(0700); err != nil {
		return err
	}
	if err = out.Sync(); err != nil {
		return err
	}
	if err = out.Close(); err != nil {
		return err
	}
	out = nil
	return nil
}
