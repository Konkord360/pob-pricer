package pricer

import (
	"fmt"
	"strings"
	"sync"

	"github.com/konrad/pob-pricer/internal/models"
	"github.com/konrad/pob-pricer/internal/ninja"
	"github.com/konrad/pob-pricer/internal/trade"
)

// Pricer orchestrates pricing from both poe.ninja and the trade API.
type Pricer struct {
	NinjaClient *ninja.Client
	TradeClient *trade.Client
	League      string
	DivinePrice float64

	// Cached data
	uniqueItems []ninja.ItemLine
	gemItems    []ninja.ItemLine

	MinValueMult float64 // Default 0.8 (80%)
}

// StatusCallback is called to report progress during pricing.
type StatusCallback func(msg string)

// New creates a new Pricer for the given league.
func New(league string) *Pricer {
	return &Pricer{
		NinjaClient:  ninja.NewClient(league),
		TradeClient:  trade.NewClient(league),
		League:       league,
		MinValueMult: 0.8,
	}
}

// Init loads pricing data from poe.ninja and trade stat mappings.
func (p *Pricer) Init(statusCb StatusCallback) error {
	var wg sync.WaitGroup
	var ninjaErr, gemErr, divErr, statsErr error

	statusCb("Fetching unique item prices from poe.ninja...")
	wg.Add(4)

	go func() {
		defer wg.Done()
		var err error
		p.uniqueItems, err = p.NinjaClient.FetchAllUniques()
		ninjaErr = err
	}()

	go func() {
		defer wg.Done()
		var err error
		p.gemItems, err = p.NinjaClient.FetchGems()
		gemErr = err
	}()

	go func() {
		defer wg.Done()
		var err error
		p.DivinePrice, err = p.NinjaClient.FetchDivinePrice()
		if err == nil {
			trade.SetDivinePrice(p.DivinePrice)
		}
		divErr = err
	}()

	go func() {
		defer wg.Done()
		statsErr = p.TradeClient.LoadStats()
	}()

	wg.Wait()

	if ninjaErr != nil {
		statusCb(fmt.Sprintf("Warning: failed to fetch unique prices: %v", ninjaErr))
	}
	if gemErr != nil {
		statusCb(fmt.Sprintf("Warning: failed to fetch gem prices: %v", gemErr))
	}
	if divErr != nil {
		statusCb(fmt.Sprintf("Warning: failed to fetch divine price: %v", divErr))
		p.DivinePrice = 200 // fallback
	}
	if statsErr != nil {
		return fmt.Errorf("failed to load trade stats (required for rare pricing): %w", statsErr)
	}

	statusCb(fmt.Sprintf("Loaded %d unique items, %d gems. Divine = %.0fc",
		len(p.uniqueItems), len(p.gemItems), p.DivinePrice))

	return nil
}

// PriceGems prices all gems using poe.ninja data.
func (p *Pricer) PriceGems(gems []models.Gem) []models.Gem {
	result := make([]models.Gem, len(gems))
	copy(result, gems)

	leagueSlug := LeagueSlug(p.League)

	for i := range result {
		price, detailsID, found := ninja.FindGemPrice(p.gemItems, result[i].Name, result[i].SearchLevel, result[i].SearchQuality)
		if found {
			result[i].Price = price
			result[i].Priced = true
			if detailsID != "" {
				result[i].TradeURL = fmt.Sprintf("https://poe.ninja/poe1/economy/%s/skill-gems/%s", leagueSlug, detailsID)
			}
		} else {
			result[i].PriceError = "not found on poe.ninja"
		}
	}

	return result
}

// PriceGem prices a single gem using poe.ninja data (used by the TUI gem editor for re-search).
func (p *Pricer) PriceGem(gem *models.Gem) {
	leagueSlug := LeagueSlug(p.League)
	price, detailsID, found := ninja.FindGemPrice(p.gemItems, gem.Name, gem.SearchLevel, gem.SearchQuality)
	if found {
		gem.Price = price
		gem.Priced = true
		gem.PriceError = ""
		if detailsID != "" {
			gem.TradeURL = fmt.Sprintf("https://poe.ninja/poe1/economy/%s/skill-gems/%s", leagueSlug, detailsID)
		}
	} else {
		gem.PriceError = fmt.Sprintf("not found on poe.ninja for %d/%d", gem.SearchLevel, gem.SearchQuality)
		gem.Priced = false
	}
}

// PriceUniques prices all unique items using poe.ninja data.
func (p *Pricer) PriceUniques(items []models.Item) []models.Item {
	result := make([]models.Item, len(items))
	copy(result, items)

	leagueSlug := LeagueSlug(p.League)

	for i := range result {
		price, detailsID, categorySlug, found := ninja.FindUniquePrice(p.uniqueItems, result[i].Name, result[i].BaseType)
		if found {
			result[i].PriceMin = price
			result[i].PriceMax = price
			result[i].PriceCurrency = "chaos"
			result[i].Priced = true
			if detailsID != "" && categorySlug != "" {
				result[i].TradeURL = fmt.Sprintf("https://poe.ninja/poe1/economy/%s/%s/%s", leagueSlug, categorySlug, detailsID)
			}
		} else {
			result[i].PriceError = "not found on poe.ninja"
		}
	}

	return result
}

// PriceRare prices a single rare item using the trade API.
func (p *Pricer) PriceRare(item *models.Item) {
	minP, maxP, tradeURL, _, err := p.TradeClient.SearchRareItem(*item, p.MinValueMult)
	if err != nil {
		item.PriceError = err.Error()
		item.Priced = false
		return
	}
	item.PriceMin = minP
	item.PriceMax = maxP
	item.PriceCurrency = "chaos"
	item.Priced = true
	item.TradeURL = tradeURL
}

// PriceRares prices all rare items using the trade API (sequentially due to rate limits).
func (p *Pricer) PriceRares(items []models.Item, statusCb StatusCallback) []models.Item {
	result := make([]models.Item, len(items))
	copy(result, items)

	for i := range result {
		statusCb(fmt.Sprintf("Searching trade for: %s (%s)...", result[i].BaseType, result[i].Slot))
		minP, maxP, tradeURL, cached, err := p.TradeClient.SearchRareItem(result[i], p.MinValueMult)
		if err != nil {
			result[i].PriceError = err.Error()
			result[i].Priced = false
			statusCb(fmt.Sprintf("  -> %s", err.Error()))
		} else {
			result[i].PriceMin = minP
			result[i].PriceMax = maxP
			result[i].PriceCurrency = "chaos"
			result[i].Priced = true
			result[i].TradeURL = tradeURL
			tag := ""
			if cached {
				tag = " (cached)"
			}
			statusCb(fmt.Sprintf("  -> %.0f-%.0fc%s", minP, maxP, tag))
		}
	}

	return result
}

// ClassifyItems separates items into uniques and rares.
func ClassifyItems(items []models.Item) (uniques, rares []models.Item) {
	for _, item := range items {
		// Skip items without a slot (not equipped)
		if item.Slot == "" {
			continue
		}
		switch item.Rarity {
		case models.RarityUnique, models.RarityRelic:
			uniques = append(uniques, item)
		case models.RarityRare:
			rares = append(rares, item)
		case models.RarityMagic:
			// Magic items could potentially be priced like rares
			// but for now, we skip them (usually flasks)
			if hasSignificantMods(item) {
				rares = append(rares, item)
			}
		}
	}
	return
}

// hasSignificantMods checks if an item has mods worth pricing.
func hasSignificantMods(item models.Item) bool {
	count := 0
	for _, mod := range item.Mods {
		if mod.Type == models.ModTypeExplicit || mod.Type == models.ModTypeFractured {
			count++
		}
	}
	return count >= 2
}

// CalculateTotals computes subtotals and grand total.
func CalculateTotals(gems []models.Gem, uniques []models.Item, rares []models.Item) models.PriceResult {
	result := models.PriceResult{
		Gems:    gems,
		Uniques: uniques,
		Rares:   rares,
	}

	for _, g := range gems {
		if g.Included && g.Priced {
			result.GemTotal += g.Price
		}
	}

	for _, u := range uniques {
		if u.Included && u.Priced {
			result.UniqueTotal += u.PriceMin
		}
	}

	for _, r := range rares {
		if r.Included && r.Priced {
			result.RareMinTotal += r.PriceMin
			result.RareMaxTotal += r.PriceMax
		}
	}

	result.GrandTotal = result.GemTotal + result.UniqueTotal + (result.RareMinTotal+result.RareMaxTotal)/2

	return result
}

// FormatPrice formats a price for display.
func FormatPrice(chaosValue float64, divinePrice float64) string {
	if chaosValue <= 0 {
		return "N/A"
	}
	if divinePrice > 0 && chaosValue >= divinePrice {
		divines := chaosValue / divinePrice
		return fmt.Sprintf("%.0fc (%.1fdiv)", chaosValue, divines)
	}
	return fmt.Sprintf("%.0fc", chaosValue)
}

// FormatPriceRange formats a min-max price range for display.
func FormatPriceRange(minPrice, maxPrice float64, divinePrice float64) string {
	if minPrice <= 0 && maxPrice <= 0 {
		return "N/A"
	}

	minStr := formatShortPrice(minPrice, divinePrice)
	maxStr := formatShortPrice(maxPrice, divinePrice)

	if minPrice == maxPrice || (maxPrice-minPrice)/maxPrice < 0.1 {
		return fmt.Sprintf("~%s", minStr)
	}
	return fmt.Sprintf("~%s-%s", minStr, maxStr)
}

func formatShortPrice(chaos float64, divinePrice float64) string {
	if divinePrice > 0 && chaos >= divinePrice {
		return fmt.Sprintf("%.1fdiv", chaos/divinePrice)
	}
	if chaos >= 1000 {
		return fmt.Sprintf("%.1fkc", chaos/1000)
	}
	return fmt.Sprintf("%.0fc", chaos)
}

// LeagueSlug converts a league name to a poe.ninja URL slug.
// e.g. "Standard" -> "standard", "Legacy of Phrecia" -> "legacy-of-phrecia"
func LeagueSlug(league string) string {
	return strings.ToLower(strings.ReplaceAll(league, " ", "-"))
}

// FilterGems removes disabled gems and zero-value entries.
func FilterGems(gems []models.Gem) []models.Gem {
	var result []models.Gem
	for _, g := range gems {
		// Skip disabled gems
		if !g.Enabled {
			continue
		}
		// Skip common support gems with "default" level that are essentially free
		if g.Level <= 1 && g.Quality == 0 {
			continue
		}
		// Skip gems with names suggesting they're not real gems
		nameLower := strings.ToLower(g.Name)
		if strings.Contains(nameLower, "portal") {
			continue
		}
		result = append(result, g)
	}
	return result
}
