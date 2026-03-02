package ninja

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	baseURL = "https://poe.ninja/poe1/api/economy/stash/current"
)

// Client is a poe.ninja API client with in-memory caching.
type Client struct {
	httpClient *http.Client
	league     string
	mu         sync.Mutex
	cache      map[string]*cachedResponse
}

type cachedResponse struct {
	data      []byte
	fetchedAt time.Time
}

const cacheTTL = 1 * time.Hour

// NewClient creates a new poe.ninja client for the given league.
func NewClient(league string) *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 30 * time.Second},
		league:     league,
		cache:      make(map[string]*cachedResponse),
	}
}

// ItemOverviewResponse represents poe.ninja's item overview response.
type ItemOverviewResponse struct {
	Lines []ItemLine `json:"lines"`
}

// ItemLine represents a single item price entry.
type ItemLine struct {
	ID           int     `json:"id"`
	Name         string  `json:"name"`
	BaseType     string  `json:"baseType"`
	Links        int     `json:"links"`
	ItemClass    int     `json:"itemClass"`
	ChaosValue   float64 `json:"chaosValue"`
	ExaltedValue float64 `json:"exaltedValue"`
	DivineValue  float64 `json:"divineValue"`
	Count        int     `json:"count"`
	ListingCount int     `json:"listingCount"`
	DetailsID    string  `json:"detailsId"`
	Variant      string  `json:"variant"`
	GemLevel     int     `json:"gemLevel"`
	GemQuality   int     `json:"gemQuality"`
	Corrupted    bool    `json:"corrupted"`
	ItemType     string  `json:"itemType"`

	// Set by FetchAllUniques to identify the URL slug for poe.ninja links.
	CategorySlug string `json:"-"`
}

// CurrencyOverviewResponse represents poe.ninja's currency overview response.
type CurrencyOverviewResponse struct {
	Lines           []CurrencyLine   `json:"lines"`
	CurrencyDetails []CurrencyDetail `json:"currencyDetails"`
}

// CurrencyLine represents a single currency price entry.
type CurrencyLine struct {
	CurrencyTypeName string  `json:"currencyTypeName"`
	ChaosEquivalent  float64 `json:"chaosEquivalent"`
}

// CurrencyDetail represents currency metadata.
type CurrencyDetail struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	TradeID string `json:"tradeId"`
}

// FetchUniqueItems fetches unique item prices for a given item type category.
// itemType is one of: UniqueWeapon, UniqueArmour, UniqueAccessory, UniqueFlask, UniqueJewel
func (c *Client) FetchUniqueItems(itemType string) ([]ItemLine, error) {
	url := fmt.Sprintf("%s/item/overview?league=%s&type=%s", baseURL, c.league, itemType)
	body, err := c.cachedGet(url)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", itemType, err)
	}

	var resp ItemOverviewResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parse %s: %w", itemType, err)
	}

	return resp.Lines, nil
}

// FetchAllUniques fetches unique items from all equipment categories.
func (c *Client) FetchAllUniques() ([]ItemLine, error) {
	// Map API type to poe.ninja URL slug
	typeToSlug := map[string]string{
		"UniqueWeapon":    "unique-weapons",
		"UniqueArmour":    "unique-armours",
		"UniqueAccessory": "unique-accessories",
		"UniqueFlask":     "unique-flasks",
		"UniqueJewel":     "unique-jewels",
	}

	types := []string{
		"UniqueWeapon",
		"UniqueArmour",
		"UniqueAccessory",
		"UniqueFlask",
		"UniqueJewel",
	}

	var allItems []ItemLine
	var mu sync.Mutex
	var wg sync.WaitGroup
	var firstErr error

	for _, t := range types {
		wg.Add(1)
		go func(itemType string) {
			defer wg.Done()
			items, err := c.FetchUniqueItems(itemType)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				return
			}
			slug := typeToSlug[itemType]
			for i := range items {
				items[i].CategorySlug = slug
			}
			allItems = append(allItems, items...)
		}(t)
	}

	wg.Wait()
	if firstErr != nil {
		return allItems, firstErr // Return partial results + error
	}
	return allItems, nil
}

// FetchGems fetches all gem prices.
func (c *Client) FetchGems() ([]ItemLine, error) {
	url := fmt.Sprintf("%s/item/overview?league=%s&type=SkillGem", baseURL, c.league)
	body, err := c.cachedGet(url)
	if err != nil {
		return nil, fmt.Errorf("fetch gems: %w", err)
	}

	var resp ItemOverviewResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parse gems: %w", err)
	}

	return resp.Lines, nil
}

// FetchDivinePrice fetches the chaos equivalent price of a Divine Orb.
func (c *Client) FetchDivinePrice() (float64, error) {
	url := fmt.Sprintf("%s/currency/overview?league=%s&type=Currency", baseURL, c.league)
	body, err := c.cachedGet(url)
	if err != nil {
		return 0, fmt.Errorf("fetch currency: %w", err)
	}

	var resp CurrencyOverviewResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return 0, fmt.Errorf("parse currency: %w", err)
	}

	for _, line := range resp.Lines {
		if strings.EqualFold(line.CurrencyTypeName, "Divine Orb") {
			return line.ChaosEquivalent, nil
		}
	}

	return 0, fmt.Errorf("divine orb not found in currency data")
}

// FindUniquePrice finds the chaos price for a unique item by name.
// It prefers 0-link variants unless the item has specific link count.
// Returns the price, the detailsId slug, the category slug, and whether a match was found.
func FindUniquePrice(items []ItemLine, name string, baseType string) (float64, string, string, bool) {
	nameLower := strings.ToLower(strings.TrimSpace(name))
	baseLower := strings.ToLower(strings.TrimSpace(baseType))

	var bestMatch *ItemLine
	for i := range items {
		itemNameLower := strings.ToLower(items[i].Name)
		if itemNameLower != nameLower {
			continue
		}

		// If baseType is specified, also match it
		if baseLower != "" && strings.ToLower(items[i].BaseType) != baseLower {
			// Try partial match (PoB sometimes has slightly different base names)
			if !strings.Contains(strings.ToLower(items[i].BaseType), baseLower) &&
				!strings.Contains(baseLower, strings.ToLower(items[i].BaseType)) {
				continue
			}
		}

		// Prefer 0-link variant (non-linked price)
		if items[i].Links == 0 {
			return items[i].ChaosValue, items[i].DetailsID, items[i].CategorySlug, true
		}
		if bestMatch == nil || items[i].Links < bestMatch.Links {
			bestMatch = &items[i]
		}
	}

	if bestMatch != nil {
		return bestMatch.ChaosValue, bestMatch.DetailsID, bestMatch.CategorySlug, true
	}

	return 0, "", "", false
}

// FindGemPrice finds the chaos price for a gem by name, level, and quality.
// Returns the price, the detailsId slug for poe.ninja links, and whether a match was found.
// If no exact name match is found and the name doesn't already end with " Support",
// it retries with " Support" appended (PoB sometimes omits this suffix).
func FindGemPrice(gems []ItemLine, name string, level int, quality int) (float64, string, bool) {
	nameLower := strings.ToLower(strings.TrimSpace(name))

	if price, detailsID, found := findGemByName(gems, nameLower, level, quality); found {
		return price, detailsID, true
	}

	// Retry with " Support" suffix — PoB often stores support gems without it
	// (e.g. "Multistrike" instead of "Multistrike Support")
	if !strings.HasSuffix(nameLower, " support") {
		return findGemByName(gems, nameLower+" support", level, quality)
	}

	return 0, "", false
}

// findGemByName searches gems for an exact name match and returns the best level/quality match.
func findGemByName(gems []ItemLine, nameLower string, level int, quality int) (float64, string, bool) {
	var bestMatch *ItemLine
	var bestScore int // Higher = better match

	for i := range gems {
		gemNameLower := strings.ToLower(gems[i].Name)
		if gemNameLower != nameLower {
			continue
		}

		score := 0

		// Exact level+quality match is best
		if gems[i].GemLevel == level && gems[i].GemQuality == quality {
			score = 100
		} else if gems[i].GemLevel == level {
			score = 50
		} else if gems[i].GemLevel == 20 && gems[i].GemQuality == 20 {
			// Fallback: standard 20/20 gem
			score = 10
		} else {
			score = 1
		}

		if bestMatch == nil || score > bestScore {
			bestMatch = &gems[i]
			bestScore = score
		}
	}

	if bestMatch != nil {
		return bestMatch.ChaosValue, bestMatch.DetailsID, true
	}

	return 0, "", false
}

// cachedGet performs a GET request with caching.
func (c *Client) cachedGet(url string) ([]byte, error) {
	c.mu.Lock()
	if cached, ok := c.cache[url]; ok && time.Since(cached.fetchedAt) < cacheTTL {
		c.mu.Unlock()
		return cached.data, nil
	}
	c.mu.Unlock()

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "pob-pricer/1.0 (PoB build cost estimator)")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d from poe.ninja", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	c.cache[url] = &cachedResponse{data: body, fetchedAt: time.Now()}
	c.mu.Unlock()

	return body, nil
}
