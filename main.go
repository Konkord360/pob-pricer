package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/konrad/pob-pricer/internal/cache"
	"github.com/konrad/pob-pricer/internal/models"
	"github.com/konrad/pob-pricer/internal/pob"
	"github.com/konrad/pob-pricer/internal/pricer"
	"github.com/konrad/pob-pricer/internal/trade"
	"github.com/konrad/pob-pricer/internal/tui"
)

func main() {
	leagueFlag := flag.String("league", "", "League name (auto-detected if not specified)")
	minValueFlag := flag.Int("min-value", 80, "Minimum value multiplier for rare item mod matching (0-100)")
	cacheTTLFlag := flag.Int("cache-ttl", 60, "Cache TTL in minutes for trade API results (0 to disable)")
	noCacheFlag := flag.Bool("no-cache", false, "Disable trade API result caching")
	flag.Parse()

	// Get PoB code from argument or stdin
	var pobCode string
	if flag.NArg() > 0 {
		pobCode = strings.Join(flag.Args(), "")
	} else {
		// Check if stdin has data
		stat, _ := os.Stdin.Stat()
		if (stat.Mode() & os.ModeCharDevice) == 0 {
			data, err := io.ReadAll(os.Stdin)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error reading stdin: %v\n", err)
				os.Exit(1)
			}
			pobCode = string(data)
		}
	}

	if pobCode == "" {
		fmt.Fprintln(os.Stderr, "Usage: pob-pricer [flags] <pob-code>")
		fmt.Fprintln(os.Stderr, "  Or pipe PoB code via stdin: echo '<pob-code>' | pob-pricer")
		fmt.Fprintln(os.Stderr, "")
		fmt.Fprintln(os.Stderr, "Flags:")
		flag.PrintDefaults()
		os.Exit(1)
	}

	pobCode = strings.TrimSpace(pobCode)

	// Decode PoB export
	fmt.Fprintln(os.Stderr, "Decoding PoB export...")
	xmlData, err := pob.Decode(pobCode)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to decode PoB code: %v\n", err)
		os.Exit(1)
	}

	// Parse items and gems
	fmt.Fprintln(os.Stderr, "Parsing items and gems...")
	items, err := pob.ParseItems(xmlData)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to parse items: %v\n", err)
		os.Exit(1)
	}

	gems, err := pob.ParseGems(xmlData)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to parse gems: %v\n", err)
		os.Exit(1)
	}

	// Filter gems
	gems = pricer.FilterGems(gems)

	// Classify items
	uniques, rares := pricer.ClassifyItems(items)

	fmt.Fprintf(os.Stderr, "Found %d gems, %d uniques, %d rares\n", len(gems), len(uniques), len(rares))

	// Detect league
	league := *leagueFlag
	if league == "" {
		fmt.Fprintln(os.Stderr, "Auto-detecting challenge league...")
		tradeClient := trade.NewClient("")
		detected, err := tradeClient.DetectChallengeLeague()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: %v\n", err)
		}
		league = detected
		fmt.Fprintf(os.Stderr, "Using league: %s\n", league)
	}

	// Initialize pricer
	p := pricer.New(league)
	p.MinValueMult = float64(*minValueFlag) / 100.0

	// Set up disk cache for trade API results
	if !*noCacheFlag && *cacheTTLFlag > 0 {
		ttl := time.Duration(*cacheTTLFlag) * time.Minute
		dc, err := cache.New("", ttl)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to initialize cache: %v\n", err)
		} else {
			p.TradeClient.SetCache(dc)
			fmt.Fprintf(os.Stderr, "Trade cache enabled (TTL: %dm, dir: %s)\n", *cacheTTLFlag, dc.Dir())
		}
	}

	fmt.Fprintln(os.Stderr, "Fetching pricing data...")
	err = p.Init(func(msg string) {
		fmt.Fprintf(os.Stderr, "  %s\n", msg)
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize pricer: %v\n", err)
		os.Exit(1)
	}

	// Price gems and uniques (fast, via poe.ninja)
	fmt.Fprintln(os.Stderr, "Pricing gems and uniques...")
	pricedGems := p.PriceGems(gems)
	pricedUniques := p.PriceUniques(uniques)

	// Price rares (slower, via trade API)
	fmt.Fprintln(os.Stderr, "Pricing rare items (this may take a moment)...")
	pricedRares := p.PriceRares(rares, func(msg string) {
		fmt.Fprintf(os.Stderr, "  %s\n", msg)
	})

	// Print summary before TUI
	totals := pricer.CalculateTotals(pricedGems, pricedUniques, pricedRares)
	fmt.Fprintf(os.Stderr, "\nInitial estimate: %s\n", pricer.FormatPrice(totals.GrandTotal, p.DivinePrice))
	fmt.Fprintln(os.Stderr, "Launching interactive view...")

	// Verify we have data to display
	if len(pricedGems) == 0 && len(pricedUniques) == 0 && len(pricedRares) == 0 {
		fmt.Fprintln(os.Stderr, "No items found to price. Check your PoB export code.")
		// Print debug info
		printDebugInfo(items, gems)
		os.Exit(1)
	}

	// Launch TUI
	model := tui.NewModel(pricedGems, pricedUniques, pricedRares, p.DivinePrice, league, p)
	program := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "TUI error: %v\n", err)
		os.Exit(1)
	}
}

func printDebugInfo(items []models.Item, gems []models.Gem) {
	fmt.Fprintf(os.Stderr, "\nDebug: %d total items parsed:\n", len(items))
	for _, item := range items {
		fmt.Fprintf(os.Stderr, "  [%s] %s - %s (slot: %s, mods: %d)\n",
			item.Rarity, item.Name, item.BaseType, item.Slot, len(item.Mods))
	}
	fmt.Fprintf(os.Stderr, "\nDebug: %d total gems parsed:\n", len(gems))
	for _, gem := range gems {
		fmt.Fprintf(os.Stderr, "  %s (%d/%d) [%s]\n",
			gem.Name, gem.Level, gem.Quality, gem.Group)
	}
}
