// Copyright (c) 2015-present Brent Farris. MIT License.

package project

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

// AlwaysPackageReview lists explicit roots only. An asset can be kept by
// several independent rules, even if ordinary references also reach it.
type AlwaysPackageReview struct {
	Assets   map[string]*PackageInclusion
	Warnings []string
}

type PackageInclusion struct {
	ID, Path             string
	Asset, Stock         bool
	Export               string
	Folders, Expressions []string
}

func stockFiles(root *pfs.FileSystem) (map[string]bool, error) {
	files, err := root.ReadDir(pfs.StockFolder)
	if err != nil {
		return nil, err
	}
	stock := make(map[string]bool, len(files))
	for _, f := range files {
		if !f.IsDir() {
			stock[f.Name()] = false
		}
	}
	return stock, nil
}

// ReviewAlwaysPackage uses the current settings draft without cooking assets.
// A project opened for inspection may not have an exported SDK yet.
func ReviewAlwaysPackage(root *pfs.FileSystem, cache *db.Cache, expression string) (AlwaysPackageReview, error) {
	list, err := cache.Snapshot()
	if err != nil {
		return AlwaysPackageReview{}, err
	}
	stock, err := stockFiles(root)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return AlwaysPackageReview{}, err
	}
	review, _, err := resolveAlwaysPackage(root, list, stock, expression)
	return review, err
}

// Build aliases once, before the graph adds internal Go symbols. Only
// explicit rules appear in the review. The packer follows dependencies later.
func resolveAlwaysPackage(root *pfs.FileSystem, list []db.CachedContent, stock map[string]bool, expression string) (AlwaysPackageReview, map[string]string, error) {
	review := AlwaysPackageReview{Assets: map[string]*PackageInclusion{}}
	ids := map[string]string{}
	paths := map[string]string{}
	include := func(id string) *PackageInclusion {
		if row := review.Assets[id]; row != nil {
			return row
		}
		row := &PackageInclusion{ID: id, Path: paths[id], Stock: strings.HasPrefix(id, stockKey(""))}
		review.Assets[id] = row
		return row
	}
	// Read each ancestor at most once. Flattened import defaults do not say
	// which folders to edit, and a packaging edit needs no reimport.
	folders := map[string]bool{}
	for _, cc := range list {
		if cc.IsTerrain() {
			continue
		}
		id := cc.Id()
		ids[id] = id
		paths[id] = cc.Path
		if cc.Config.Export != "" {
			include(id).Export = cc.Config.Export
		}
		if cc.Virtual {
			paths[id] = id
			continue
		}
		ids[cc.Path] = id
		ids[strings.TrimPrefix(cc.Path, pfs.ContentFolder+"/")] = id
		if cc.Config.AlwaysPackage {
			include(id).Asset = true
		}
		for dir := path.Dir(cc.Path); dir == pfs.ContentFolder || strings.HasPrefix(dir, pfs.ContentFolder+"/"); dir = path.Dir(dir) {
			enabled, ok := folders[dir]
			if !ok {
				m, err := db.ReadManifest(root, dir)
				if err != nil {
					return review, nil, err
				}
				enabled = m.Defaults.AlwaysPackage
				folders[dir] = enabled
			}
			if enabled && !cc.Missing {
				row := include(id)
				row.Folders = append(row.Folders, dir)
			}
		}
	}
	for name := range stock {
		paths[stockKey(name)] = name
		if ids[name] == "" {
			ids[name] = stockKey(name)
		}
	}
	for name := range stock {
		if face, ok := strings.CutSuffix(name, ".bin"); ok && ids[face] == "" {
			ids[face] = stockKey(name)
		}
	}
	for _, pattern := range strings.Split(expression, ",") {
		pattern = strings.TrimSpace(pattern)
		if pattern == "" {
			continue
		}
		if _, err := path.Match(pattern, ""); err != nil {
			review.Warnings = append(review.Warnings, fmt.Sprintf("always package %q: %v", pattern, err))
			continue
		}
		found := false
		for name, id := range ids {
			match, _ := path.Match(pattern, name)
			if match || name == pattern {
				row := include(id)
				if !slices.Contains(row.Expressions, pattern) {
					row.Expressions = append(row.Expressions, pattern)
				}
				found = true
			}
		}
		if !found {
			review.Warnings = append(review.Warnings, fmt.Sprintf("always package %q matches no content or stock assets", pattern))
		}
	}
	return review, ids, nil
}
