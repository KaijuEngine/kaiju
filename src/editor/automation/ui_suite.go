// Copyright (c) 2015-present Brent Farris. MIT License.
package automation

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"io/fs"
	"maps"
	"slices"
	"uuid"

	"kaijuengine.com/editor/authoring"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/ui/kui"
)

// Scenarios are project review data, never runtime content. A suite follows
// the screen's asset ID through renames. Baselines are immutable and shared.
const (
	studioReviewDir  = "database/ui-scenarios"
	maxSuiteBytes    = 8 << 20
	maxBaselineBytes = 72 << 20
)

type StudioSuite struct {
	Version     int                          `json:"version"`
	Asset       string                       `json:"asset"`
	Revision    string                       `json:"-"`
	Scenarios   []StudioScenario             `json:"scenarios"`
	Protections []authoring.StudioProtection `json:"protections,omitempty"`
	Baselines   map[string]string            `json:"baselines,omitempty"`
}

func studioDigest(raw []byte) string { return fmt.Sprintf("%x", sha256.Sum256(raw)) }
func suitePath(asset string) string {
	return studioReviewDir + "/" + studioDigest([]byte(asset)) + ".json"
}

func (s StudioSuite) Find(name string) (StudioScenario, bool) {
	for _, item := range s.Scenarios {
		if item.Name == name {
			return item, true
		}
	}
	return StudioScenario{}, false
}

func (s *StudioSuite) Put(item StudioScenario) error {
	if err := item.Validate(); err != nil {
		return err
	}
	// Copy on write so a failed commit doesn't mutate the last good suite.
	items := slices.Clone(s.Scenarios)
	for i, old := range items {
		if old.Name == item.Name {
			items[i] = item
			s.Scenarios = items
			return nil
		}
	}
	if len(items) >= 64 {
		return errors.New("a screen supports up to 64 scenarios")
	}
	s.Scenarios = append(items, item)
	return nil
}

func (s *StudioSuite) Remove(name string) error {
	for i, c := range s.Scenarios {
		if c.Name == name {
			s.Scenarios = slices.Delete(slices.Clone(s.Scenarios), i, i+1)
			s.Baselines = maps.Clone(s.Baselines)
			delete(s.Baselines, name)
			return nil
		}
	}
	return fmt.Errorf("unknown UI scenario %q", name)
}

func (s StudioSuite) validate(asset string) error {
	if s.Version != 1 || s.Asset != asset || asset == "" || len(s.Scenarios) > 64 {
		return errors.New("invalid UI suite version, identity or scenario count")
	}
	if err := authoring.ValidateStudioProtections(s.Protections); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, item := range s.Scenarios {
		if seen[item.Name] {
			return fmt.Errorf("duplicate UI scenario %q", item.Name)
		}
		seen[item.Name] = true
		if err := item.Validate(); err != nil {
			return fmt.Errorf("scenario %q: %w", item.Name, err)
		}
	}
	for name, digest := range s.Baselines {
		if !seen[name] || !studioHashValid(digest) {
			return fmt.Errorf("invalid UI baseline for %q", name)
		}
	}
	return nil
}

func studioHashValid(hash string) bool {
	if len(hash) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(hash)
	return err == nil
}
func readReview(files *pfs.FileSystem, path string, limit int64) ([]byte, error) {
	f, err := files.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(raw)) > limit {
		return nil, errors.New("UI review file exceeds size limit")
	}
	return raw, err
}

func LoadStudioSuite(files *pfs.FileSystem, asset string) (StudioSuite, error) {
	var s StudioSuite
	if files == nil || files.Root == nil {
		return s, errors.New("UI suite requires a project")
	}
	if asset == "" {
		return StudioSuite{Version: 1}, nil
	}
	raw, err := readReview(files, suitePath(asset), maxSuiteBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return StudioSuite{Version: 1, Asset: asset, Scenarios: []StudioScenario{}}, nil
	}
	if err != nil {
		return s, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return StudioSuite{}, err
	}
	if dec.Decode(new(any)) != io.EOF {
		return StudioSuite{}, errors.New("unexpected data after UI suite")
	}
	if err := s.validate(asset); err != nil {
		return StudioSuite{}, err
	}
	s.Revision = studioDigest(raw)
	return s, nil
}

func writeReview(files *pfs.FileSystem, path string, raw []byte) error {
	if err := files.MkdirAll(studioReviewDir, 0755); err != nil {
		return err
	}
	tmp := studioReviewDir + "/." + uuid.NewV7().String()
	defer files.Remove(tmp)
	if err := files.WriteFile(tmp, raw, 0644); err != nil {
		return err
	}
	return files.Rename(tmp, path)
}

// Callers hold the editor's project lock or acquire it for a headless write.
func SaveStudioSuite(files *pfs.FileSystem, asset string, s StudioSuite) (StudioSuite, error) {
	var empty StudioSuite
	if asset == "" || files == nil || files.Root == nil {
		return empty, errors.New("save this screen before saving scenarios")
	}
	if s.Asset == "" {
		s.Asset = asset
	}
	if s.Version == 0 {
		s.Version = 1
	}
	if err := s.validate(asset); err != nil {
		return empty, err
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return empty, err
	}
	raw = append(raw, '\n')
	if len(raw) > maxSuiteBytes {
		return empty, errors.New("UI suite exceeds 8 MiB")
	}
	path := suitePath(asset)
	files.Lock(path)
	defer files.Unlock(path)
	current, err := LoadStudioSuite(files, asset)
	if err != nil {
		return empty, err
	}
	if s.Revision != current.Revision {
		return empty, errors.New("UI suite changed, reload it before editing")
	}
	if err = writeReview(files, path, raw); err != nil {
		return empty, err
	}
	s.Revision = studioDigest(raw)
	return s, nil
}

// Approve only stages the pointer. Publishing the suite is the commit point.
// No automation operation has permission to approve a reference.
func (s *StudioSuite) Approve(files *pfs.FileSystem, name string, raw []byte) error {
	item, ok := s.Find(name)
	if !ok {
		return fmt.Errorf("unknown UI scenario %q", name)
	}
	if len(raw) > maxBaselineBytes {
		return errors.New("UI baseline exceeds 72 MiB")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	v := item.View
	if float64(cfg.Width) != float64(v.Width)*v.DPR || float64(cfg.Height) != float64(v.Height)*v.DPR {
		return errors.New("baseline dimensions do not match the scenario")
	}
	if _, err = png.Decode(bytes.NewReader(raw)); err != nil {
		return err
	}
	hash := studioDigest(raw)
	if err = writeReview(files, studioReviewDir+"/"+hash+".png", raw); err != nil {
		return err
	}
	s.Baselines = maps.Clone(s.Baselines)
	if s.Baselines == nil {
		s.Baselines = map[string]string{}
	}
	s.Baselines[name] = hash
	return nil
}

func (s StudioSuite) Baseline(files *pfs.FileSystem, name string) ([]byte, error) {
	hash, ok := s.Baselines[name]
	if !ok {
		return nil, nil
	}
	if !studioHashValid(hash) {
		return nil, errors.New("invalid UI baseline digest")
	}
	raw, err := readReview(files, studioReviewDir+"/"+hash+".png", maxBaselineBytes)
	if err != nil {
		return nil, err
	}
	if studioDigest(raw) != hash {
		return nil, errors.New("approved UI baseline has changed")
	}
	return raw, nil
}

// Use a private document clone so checking another fixture does not alter
// the artist's sample-specific dependency set. Recheck it after rendering.
func PrepareStudioScenario(d *authoring.Document, doc *authoring.StudioDocument, scenario StudioScenario) (*kui.Result, error) {
	if err := scenario.Validate(); err != nil {
		return nil, err
	}
	compiled, err := doc.Compile(d, scenario.Data)
	if err != nil {
		return nil, err
	}
	if backdrop := scenario.View.Backdrop; backdrop != "" {
		if err = doc.CheckAssets(d, append(compiled.Assets, backdrop)); err != nil {
			return nil, err
		}
	}
	return compiled, nil
}
