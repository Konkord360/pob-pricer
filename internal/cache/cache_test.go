package cache

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestKeyDeterministic(t *testing.T) {
	q := []byte(`{"query":{"status":{"option":"online"}},"sort":{"price":"asc"}}`)
	k1 := Key(q)
	k2 := Key(q)
	if k1 != k2 {
		t.Fatalf("Key should be deterministic: got %s and %s", k1, k2)
	}
	if len(k1) != 64 { // SHA-256 hex = 64 chars
		t.Fatalf("expected 64 hex chars, got %d", len(k1))
	}
}

func TestKeyDifferentInput(t *testing.T) {
	k1 := Key([]byte(`{"a":1}`))
	k2 := Key([]byte(`{"a":2}`))
	if k1 == k2 {
		t.Fatal("different inputs should produce different keys")
	}
}

func TestPutAndGet(t *testing.T) {
	dir := t.TempDir()
	c, err := New(dir, 1*time.Hour)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	key := "testkey123"
	err = c.Put(key, 100, 200, "https://example.com/trade/search/league/abc123")
	if err != nil {
		t.Fatalf("Put: %v", err)
	}

	got := c.Get(key)
	if got == nil {
		t.Fatal("Get returned nil for existing key")
	}
	if got.MinPrice != 100 {
		t.Errorf("MinPrice = %v, want 100", got.MinPrice)
	}
	if got.MaxPrice != 200 {
		t.Errorf("MaxPrice = %v, want 200", got.MaxPrice)
	}
	if got.TradeURL != "https://example.com/trade/search/league/abc123" {
		t.Errorf("TradeURL = %v", got.TradeURL)
	}
}

func TestGetMiss(t *testing.T) {
	dir := t.TempDir()
	c, err := New(dir, 1*time.Hour)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	got := c.Get("nonexistent")
	if got != nil {
		t.Fatal("expected nil for missing key")
	}
}

func TestExpiry(t *testing.T) {
	dir := t.TempDir()
	// TTL of 1 millisecond — should expire immediately
	c, err := New(dir, 1*time.Millisecond)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	key := "expiring"
	err = c.Put(key, 50, 60, "https://example.com")
	if err != nil {
		t.Fatalf("Put: %v", err)
	}

	time.Sleep(5 * time.Millisecond)

	got := c.Get(key)
	if got != nil {
		t.Fatal("expected nil for expired entry")
	}

	// File should have been removed
	path := filepath.Join(dir, key+".json")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("expected expired cache file to be removed")
	}
}

func TestClear(t *testing.T) {
	dir := t.TempDir()
	c, err := New(dir, 1*time.Hour)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	_ = c.Put("key1", 10, 20, "url1")
	_ = c.Put("key2", 30, 40, "url2")

	if err := c.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}

	if c.Get("key1") != nil || c.Get("key2") != nil {
		t.Error("expected all entries cleared")
	}
}

func TestCorruptFile(t *testing.T) {
	dir := t.TempDir()
	c, err := New(dir, 1*time.Hour)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	// Write a corrupt file
	path := filepath.Join(dir, "corrupt.json")
	os.WriteFile(path, []byte("not json{{{"), 0644)

	got := c.Get("corrupt")
	if got != nil {
		t.Fatal("expected nil for corrupt cache file")
	}

	// File should have been removed
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("expected corrupt cache file to be removed")
	}
}
