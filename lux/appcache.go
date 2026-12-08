package lux

import (
	"context"
	"fmt"

	"github.com/dux/sl-cal/lux/cache"
)

// Cache is the app's cache on the store cache.store names (memory or dir): read and write it with
// cache.Get, cache.GetMulti, cache.Set, cache.SetMulti, cache.Fetch and cache.FetchMulti.
func (a *App) Cache() *cache.Cache { return a.cache }

// RowCache is lux's own in-memory cache of rows and exports (lux.Cached), in this process; apps
// read its Stats.
func (a *App) RowCache() *cache.LRU { return a.rows }

// newAppCache builds the store cfg names ("" is memory, for a config built in code), with its
// lookups counted in the request profile.
func newAppCache(cfg *Config) (*cache.Cache, error) {
	store, err := newStore(cfg)
	if err != nil {
		return nil, err
	}
	c := cache.New(store)
	c.Observe(func(ctx context.Context, key string, hit bool) { recordCache(ctx, "app", key, hit) })
	return c, nil
}

func newStore(cfg *Config) (cache.Store, error) {
	c := cfg.Cache
	switch c.Store {
	case "", "memory":
		return cache.NewMemory(int64(c.MaxMB) << 20), nil
	case "dir":
		return cache.NewDir(c.Dir), nil
	}
	return nil, fmt.Errorf("lux: unknown cache.store %q", c.Store)
}
