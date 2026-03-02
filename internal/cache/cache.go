package cache

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// TradeResult is the cached result of a trade API search.
type TradeResult struct {
	MinPrice float64   `json:"min_price"`
	MaxPrice float64   `json:"max_price"`
	TradeURL string    `json:"trade_url"`
	CachedAt time.Time `json:"cached_at"`
}

// DiskCache provides file-based caching for trade API results.
type DiskCache struct {
	dir string
	ttl time.Duration
}

// New creates a new DiskCache.
// If dir is empty, it defaults to ~/.cache/pob-pricer/trade.
func New(dir string, ttl time.Duration) (*DiskCache, error) {
	if dir == "" {
		cacheDir, err := os.UserCacheDir()
		if err != nil {
			cacheDir = filepath.Join(os.TempDir(), "pob-pricer-cache")
		}
		dir = filepath.Join(cacheDir, "pob-pricer", "trade")
	}

	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("create cache dir: %w", err)
	}

	return &DiskCache{dir: dir, ttl: ttl}, nil
}

// Key computes a cache key from the raw JSON query body.
// The query body already encodes all mods, base type, min values, etc.
func Key(queryJSON []byte) string {
	h := sha256.Sum256(queryJSON)
	return fmt.Sprintf("%x", h)
}

// Get looks up a cached result. Returns nil if not found or expired.
func (c *DiskCache) Get(key string) *TradeResult {
	path := filepath.Join(c.dir, key+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	var result TradeResult
	if err := json.Unmarshal(data, &result); err != nil {
		// Corrupt cache file — remove it
		os.Remove(path)
		return nil
	}

	if time.Since(result.CachedAt) > c.ttl {
		// Expired
		os.Remove(path)
		return nil
	}

	return &result
}

// Put stores a result in the cache.
func (c *DiskCache) Put(key string, minPrice, maxPrice float64, tradeURL string) error {
	result := TradeResult{
		MinPrice: minPrice,
		MaxPrice: maxPrice,
		TradeURL: tradeURL,
		CachedAt: time.Now(),
	}

	data, err := json.Marshal(result)
	if err != nil {
		return fmt.Errorf("marshal cache entry: %w", err)
	}

	path := filepath.Join(c.dir, key+".json")
	return os.WriteFile(path, data, 0644)
}

// Clear removes all cached files.
func (c *DiskCache) Clear() error {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".json" {
			os.Remove(filepath.Join(c.dir, e.Name()))
		}
	}
	return nil
}

// Dir returns the cache directory path.
func (c *DiskCache) Dir() string {
	return c.dir
}
