package trade

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/konrad/pob-pricer/internal/cache"
	"github.com/konrad/pob-pricer/internal/models"
)

const (
	tradeBaseURL = "https://www.pathofexile.com"
	userAgent    = "pob-pricer/1.0 (PoB build cost estimator)"
)

// Client is a PoE Trade API client.
type Client struct {
	httpClient   *http.Client
	rateLimiter  *RateLimiter
	league       string
	statMatcher  *StatMatcher
	cache        *cache.DiskCache
	searchStatus string // "securable" (instant buyout) or "any"
}

// NewClient creates a new PoE Trade API client.
func NewClient(league string) *Client {
	return &Client{
		httpClient:   &http.Client{Timeout: 30 * time.Second},
		rateLimiter:  NewRateLimiter(),
		league:       league,
		searchStatus: "securable",
	}
}

// SetCache sets the disk cache for trade API results.
func (c *Client) SetCache(dc *cache.DiskCache) {
	c.cache = dc
}

// SetSearchStatus sets the trade search status filter.
// Use "securable" for instant buyout only, or "any" for all listings.
func (c *Client) SetSearchStatus(status string) {
	c.searchStatus = status
}

// GetSearchStatus returns the current trade search status filter.
func (c *Client) GetSearchStatus() string {
	return c.searchStatus
}

// StatsLoaded returns whether trade stats have been loaded (required for rare item searches).
func (c *Client) StatsLoaded() bool {
	return c.statMatcher != nil
}

// -- League detection --

// LeagueInfo represents a league from the trade API.
type LeagueInfo struct {
	ID    string `json:"id"`
	Realm string `json:"realm"`
	Text  string `json:"text"`
}

type leaguesResponse struct {
	Result []LeagueInfo `json:"result"`
}

// FetchLeagues returns the list of active leagues.
func (c *Client) FetchLeagues() ([]LeagueInfo, error) {
	url := tradeBaseURL + "/api/trade/data/leagues"
	body, err := c.doGet(url)
	if err != nil {
		return nil, fmt.Errorf("fetch leagues: %w", err)
	}

	var resp leaguesResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parse leagues: %w", err)
	}

	return resp.Result, nil
}

// DetectChallengeLeague finds the current challenge league name.
// It looks for a non-standard, non-hardcore PC league.
func (c *Client) DetectChallengeLeague() (string, error) {
	leagues, err := c.FetchLeagues()
	if err != nil {
		return "", err
	}

	permanent := map[string]bool{
		"standard": true, "hardcore": true,
	}

	for _, league := range leagues {
		if league.Realm != "pc" {
			continue
		}
		nameLower := strings.ToLower(league.ID)
		if permanent[nameLower] {
			continue
		}
		// Skip hardcore/ruthless variants
		if strings.Contains(nameLower, "hardcore") || strings.Contains(nameLower, "ruthless") {
			continue
		}
		// Skip SSF variants
		if strings.Contains(nameLower, "ssf") {
			continue
		}
		return league.ID, nil
	}

	return "Standard", fmt.Errorf("no challenge league found, falling back to Standard")
}

// -- Stat data loading --

type statsResponse struct {
	Result []statsCategory `json:"result"`
}

type statsCategory struct {
	Label   string          `json:"label"`
	Entries []statsRawEntry `json:"entries"`
}

type statsRawEntry struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	Type string `json:"type"`
}

// LoadStats fetches the stat ID mapping from the trade API and initializes the matcher.
func (c *Client) LoadStats() error {
	url := tradeBaseURL + "/api/trade/data/stats"
	body, err := c.doGet(url)
	if err != nil {
		return fmt.Errorf("fetch stats: %w", err)
	}

	var resp statsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return fmt.Errorf("parse stats: %w", err)
	}

	var allStats []StatEntry
	for _, cat := range resp.Result {
		for _, entry := range cat.Entries {
			allStats = append(allStats, StatEntry{
				ID:   entry.ID,
				Text: entry.Text,
				Type: entry.Type,
			})
		}
	}

	c.statMatcher = NewStatMatcher(allStats)
	return nil
}

// -- Rare item search --

// SearchQuery is the JSON body for a trade search.
type SearchQuery struct {
	Query SearchQueryBody   `json:"query"`
	Sort  map[string]string `json:"sort"`
}

type SearchQueryBody struct {
	Status  SearchStatus  `json:"status"`
	Stats   []StatGroup   `json:"stats"`
	Filters SearchFilters `json:"filters,omitempty"`
	Type    string        `json:"type,omitempty"`
}

type SearchStatus struct {
	Option string `json:"option"`
}

type StatGroup struct {
	Type    string       `json:"type"`
	Filters []StatFilter `json:"filters"`
}

type StatFilter struct {
	ID       string     `json:"id"`
	Value    *StatValue `json:"value,omitempty"`
	Disabled bool       `json:"disabled"`
}

type StatValue struct {
	Min *float64 `json:"min,omitempty"`
	Max *float64 `json:"max,omitempty"`
}

type SearchFilters struct {
	TypeFilters  *TypeFilters  `json:"type_filters,omitempty"`
	MiscFilters  *MiscFilters  `json:"misc_filters,omitempty"`
	TradeFilters *TradeFilters `json:"trade_filters,omitempty"`
}

type TypeFilters struct {
	Filters TypeFilterValues `json:"filters"`
}

type TypeFilterValues struct {
	Category *FilterOption `json:"category,omitempty"`
	Rarity   *FilterOption `json:"rarity,omitempty"`
}

type FilterOption struct {
	Option string `json:"option"`
}

type MiscFilters struct {
	Filters MiscFilterValues `json:"filters"`
}

type MiscFilterValues struct {
	Corrupted *FilterOption `json:"corrupted,omitempty"`
}

type TradeFilters struct {
	Filters TradeFilterValues `json:"filters"`
}

type TradeFilterValues struct {
	SaleType *FilterOption `json:"sale_type,omitempty"`
}

// SearchResponse is the response from a trade search.
type SearchResponse struct {
	ID     string   `json:"id"`
	Result []string `json:"result"`
	Total  int      `json:"total"`
}

// FetchResponse is the response from fetching item details.
type FetchResponse struct {
	Result []FetchResult `json:"result"`
}

type FetchResult struct {
	ID      string      `json:"id"`
	Listing ListingInfo `json:"listing"`
	Item    ItemInfo    `json:"item"`
}

type ListingInfo struct {
	Price *PriceInfo `json:"price"`
}

type PriceInfo struct {
	Type     string  `json:"type"`
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
}

type ItemInfo struct {
	Name     string `json:"name"`
	TypeLine string `json:"typeLine"`
	BaseType string `json:"baseType"`
}

// SearchRareItem searches for a rare item on the trade site based on its mods.
// minValueMult is the multiplier for minimum mod values (e.g. 0.8 = 80% of the item's values).
// Returns the min/max price in chaos, the trade URL for the search, whether the result was cached, and any error.
func (c *Client) SearchRareItem(item models.Item, minValueMult float64) (minPrice, maxPrice float64, tradeURL string, cacheHit bool, err error) {
	if c.statMatcher == nil {
		return 0, 0, "", false, fmt.Errorf("stat matcher not loaded, call LoadStats first")
	}

	// Build the query
	query, err := c.buildRareQuery(item, minValueMult)
	if err != nil {
		return 0, 0, "", false, err
	}

	// Serialize query for cache key
	queryJSON, err := json.Marshal(query)
	if err != nil {
		return 0, 0, "", false, fmt.Errorf("marshal query: %w", err)
	}

	// Check cache
	if c.cache != nil {
		cacheKey := cache.Key(queryJSON)
		if cached := c.cache.Get(cacheKey); cached != nil {
			return cached.MinPrice, cached.MaxPrice, cached.TradeURL, true, nil
		}
	}

	// Execute search against the trade API
	minPrice, maxPrice, tradeURL, err = c.executeSearch(query, queryJSON)
	if err != nil {
		return 0, 0, "", false, err
	}

	// Store in cache
	if c.cache != nil {
		cacheKey := cache.Key(queryJSON)
		_ = c.cache.Put(cacheKey, minPrice, maxPrice, tradeURL)
	}

	return minPrice, maxPrice, tradeURL, false, nil
}

// SlotToCategory maps a PoB item slot name to a PoE Trade API category filter value.
// This ensures trade searches are constrained to the correct item type (e.g., gloves
// searches don't return quivers). For weapon slots, the base type is used to
// disambiguate shields, quivers, and actual weapons.
func SlotToCategory(slot, baseType string) string {
	// Abyssal socket items are always abyss jewels, regardless of parent slot
	if strings.Contains(slot, "Abyssal Socket") {
		return "jewel.abyss"
	}

	switch slot {
	case "Helmet":
		return "armour.helmet"
	case "Body Armour":
		return "armour.chest"
	case "Gloves":
		return "armour.gloves"
	case "Boots":
		return "armour.boots"
	case "Belt":
		return "accessory.belt"
	case "Amulet":
		return "accessory.amulet"
	}

	if strings.HasPrefix(slot, "Ring") {
		return "accessory.ring"
	}
	if strings.HasPrefix(slot, "Flask") {
		return "flask"
	}
	if strings.HasPrefix(slot, "Jewel") {
		bt := strings.ToLower(baseType)
		if strings.Contains(bt, "eye jewel") {
			return "jewel.abyss"
		}
		if strings.Contains(bt, "cluster jewel") {
			return "jewel.cluster"
		}
		return "jewel"
	}
	if strings.HasPrefix(slot, "Weapon") {
		// Weapon 2 (off-hand) can be a shield or quiver
		bt := strings.ToLower(baseType)
		if strings.Contains(bt, "shield") || strings.Contains(bt, "buckler") {
			return "armour.shield"
		}
		if strings.Contains(bt, "quiver") {
			return "armour.quiver"
		}
		return "weapon"
	}

	return "" // Unknown slot — don't filter
}

// buildRareQuery constructs the trade search query for a rare item.
func (c *Client) buildRareQuery(item models.Item, minValueMult float64) (SearchQuery, error) {
	// Build stat filters from enabled mods
	var statFilters []StatFilter
	for _, mod := range item.Mods {
		if !mod.Enabled {
			continue
		}

		statID, found := c.statMatcher.MatchMod(mod.Text, string(mod.Type))
		if !found {
			continue // Skip mods we can't match
		}

		filter := StatFilter{
			ID:       statID,
			Disabled: false,
		}

		// Set minimum value based on the mod's first numeric value
		if len(mod.Values) > 0 {
			// Use the first value * multiplier as minimum
			minVal := math.Floor(mod.Values[0] * minValueMult)
			// Handle negative values (like "-X mana cost")
			if mod.Values[0] < 0 {
				minVal = math.Ceil(mod.Values[0] * minValueMult)
			}
			filter.Value = &StatValue{Min: &minVal}
		}

		statFilters = append(statFilters, filter)
	}

	if len(statFilters) == 0 {
		return SearchQuery{}, fmt.Errorf("no mods matched for trade search")
	}

	query := SearchQuery{
		Query: SearchQueryBody{
			Status: SearchStatus{Option: c.searchStatus},
			Stats: []StatGroup{
				{
					Type:    "and",
					Filters: statFilters,
				},
			},
			Filters: SearchFilters{
				TypeFilters: &TypeFilters{
					Filters: func() TypeFilterValues {
						tf := TypeFilterValues{
							Rarity: &FilterOption{Option: "nonunique"},
						}
						cat := item.CategoryOverride
						if cat == "" {
							cat = SlotToCategory(item.Slot, item.BaseType)
						}
						if cat != "" {
							tf.Category = &FilterOption{Option: cat}
						}
						return tf
					}(),
				},
				TradeFilters: &TradeFilters{
					Filters: TradeFilterValues{
						SaleType: &FilterOption{Option: "priced"},
					},
				},
			},
		},
		Sort: map[string]string{"price": "asc"},
	}

	// Only include base type in search if enabled
	if item.BaseTypeEnabled {
		query.Query.Type = item.BaseType
	}

	return query, nil
}

// ModMatchResult holds the match result for a single mod against the trade API stat data.
type ModMatchResult struct {
	ModIndex int    // Index into item.Mods
	StatID   string // Matched stat ID, empty if no match
	Matched  bool
}

// MatchItemMods returns per-mod match results for display/debugging.
// Only enabled mods are matched; disabled mods get Matched=false with empty StatID.
func (c *Client) MatchItemMods(item models.Item) []ModMatchResult {
	results := make([]ModMatchResult, len(item.Mods))
	for i, mod := range item.Mods {
		results[i].ModIndex = i
		if !mod.Enabled {
			continue
		}
		if c.statMatcher == nil {
			continue
		}
		statID, found := c.statMatcher.MatchMod(mod.Text, string(mod.Type))
		results[i].StatID = statID
		results[i].Matched = found
	}
	return results
}

// BuildRareQueryJSON returns the JSON that would be sent to the trade API for debugging.
func (c *Client) BuildRareQueryJSON(item models.Item, minValueMult float64) ([]byte, error) {
	query, err := c.buildRareQuery(item, minValueMult)
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(query, "", "  ")
}

// executeSearch sends the query to the trade API and fetches prices.
func (c *Client) executeSearch(query SearchQuery, jsonBody []byte) (minPrice, maxPrice float64, tradeURL string, err error) {
	c.rateLimiter.Wait()

	searchURL := fmt.Sprintf("%s/api/trade/search/%s", tradeBaseURL, c.league)

	req, err := http.NewRequest("POST", searchURL, bytes.NewReader(jsonBody))
	if err != nil {
		return 0, 0, "", fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, 0, "", fmt.Errorf("search request: %w", err)
	}
	defer resp.Body.Close()

	c.rateLimiter.UpdateFromHeaders(resp.Header)

	if resp.StatusCode == 429 {
		retryAfter := c.rateLimiter.HandleRetryAfter(resp.Header)
		return 0, 0, "", fmt.Errorf("rate limited, retry after %s", retryAfter)
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return 0, 0, "", fmt.Errorf("search HTTP %d: %s", resp.StatusCode, string(body))
	}

	var searchResp SearchResponse
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, 0, "", fmt.Errorf("read search response: %w", err)
	}
	if err := json.Unmarshal(body, &searchResp); err != nil {
		return 0, 0, "", fmt.Errorf("parse search response: %w", err)
	}

	if len(searchResp.Result) == 0 {
		return 0, 0, "", fmt.Errorf("no results found")
	}

	// Build trade URL
	tradeURL = fmt.Sprintf("https://www.pathofexile.com/trade/search/%s/%s", c.league, searchResp.ID)

	// Fetch first few results for price range
	fetchCount := min(5, len(searchResp.Result))
	ids := strings.Join(searchResp.Result[:fetchCount], ",")

	minPrice, maxPrice, err = c.fetchPrices(ids, searchResp.ID)
	return minPrice, maxPrice, tradeURL, err
}

// fetchPrices fetches item details and extracts a price range.
func (c *Client) fetchPrices(ids string, queryID string) (minPrice, maxPrice float64, err error) {
	c.rateLimiter.Wait()

	fetchURL := fmt.Sprintf("%s/api/trade/fetch/%s?query=%s", tradeBaseURL, ids, queryID)
	req, err := http.NewRequest("GET", fetchURL, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("create fetch request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, 0, fmt.Errorf("fetch request: %w", err)
	}
	defer resp.Body.Close()

	c.rateLimiter.UpdateFromHeaders(resp.Header)

	if resp.StatusCode == 429 {
		retryAfter := c.rateLimiter.HandleRetryAfter(resp.Header)
		return 0, 0, fmt.Errorf("rate limited on fetch, retry after %s", retryAfter)
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return 0, 0, fmt.Errorf("fetch HTTP %d: %s", resp.StatusCode, string(body))
	}

	var fetchResp FetchResponse
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, 0, fmt.Errorf("read fetch response: %w", err)
	}
	if err := json.Unmarshal(body, &fetchResp); err != nil {
		return 0, 0, fmt.Errorf("parse fetch response: %w", err)
	}

	// Extract prices, converting to chaos
	var prices []float64
	for _, result := range fetchResp.Result {
		if result.Listing.Price == nil {
			continue
		}
		chaosPrice := convertToChaos(result.Listing.Price.Amount, result.Listing.Price.Currency)
		if chaosPrice > 0 {
			prices = append(prices, chaosPrice)
		}
	}

	if len(prices) == 0 {
		return 0, 0, fmt.Errorf("no prices in results")
	}

	minP := prices[0]
	maxP := prices[0]
	for _, p := range prices[1:] {
		if p < minP {
			minP = p
		}
		if p > maxP {
			maxP = p
		}
	}

	return minP, maxP, nil
}

// convertToChaos converts a price to chaos orbs.
// For now this is a simple conversion; the divine price will be injected from poe.ninja.
var divinePrice float64 = 200 // Default, updated at startup

// SetDivinePrice sets the chaos value of a Divine Orb for price conversions.
func SetDivinePrice(price float64) {
	divinePrice = price
}

func convertToChaos(amount float64, currency string) float64 {
	switch strings.ToLower(currency) {
	case "chaos":
		return amount
	case "divine":
		return amount * divinePrice
	case "exalted", "exa":
		return amount * 15 // rough estimate; exalted are cheap these days
	case "mirror":
		return amount * 50000 // rough estimate
	default:
		// Unknown currency; return as-is (assume chaos)
		return amount
	}
}

// doGet performs a GET request with rate limiting.
func (c *Client) doGet(url string) ([]byte, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}

	return io.ReadAll(resp.Body)
}
