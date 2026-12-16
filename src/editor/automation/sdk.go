package automation

import (
	"errors"
	"fmt"
	"strings"
)

func sdkLookup(b *batch, name string, a Args) (any, error) {
	search := name == "sdk.search"
	key := "symbol"
	if search {
		key = "query"
	}
	for k := range a {
		if k != key && !(search && k == "limit") {
			return nil, fmt.Errorf("%s: unknown option %q", name, k)
		}
	}
	q, _ := a[key].(string)
	q = strings.TrimSpace(q)
	if q == "" || len(q) > 256 {
		return nil, fmt.Errorf("%s requires %s (1..256 bytes)", name, key)
	}
	limit := 10
	if raw, ok := a["limit"]; ok {
		n, ok := raw.(float64)
		if i, integer := raw.(int64); integer {
			n, ok = float64(i), true
		}
		if !ok || n < 1 || n > 50 || float64(int(n)) != n {
			return nil, errors.New("sdk.search limit must be an integer in 1..50")
		}
		limit = int(n)
	}
	if b.sdk == nil {
		doc, err := b.projectSnapshot()
		if err != nil {
			return nil, err
		}
		files := doc.Files
		if files == nil {
			return nil, errors.New("SDK discovery requires an open project")
		}
		cfg, err := files.EngineConfig()
		if err != nil {
			return nil, err
		}
		root, err := files.EngineRoot()
		if err != nil {
			return nil, fmt.Errorf("resolve project SDK: %w", err)
		}
		b.sdk, err = b.sdkCache.Load(b.ctx, root, cfg.Version)
		if err != nil {
			return nil, fmt.Errorf("index project SDK: %w", err)
		}
	}
	if !search {
		return b.sdk.Describe(q)
	}
	hits, total := b.sdk.Search(q, limit)
	return Args{"matches": hits, "total": total}, nil
}
