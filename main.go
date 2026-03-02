package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/konrad/pob-pricer/internal/tui"
)

func main() {
	leagueFlag := flag.String("league", "", "League name (auto-detected if not specified)")
	minValueFlag := flag.Int("min-value", 80, "Minimum value multiplier for rare item mod matching (0-100)")
	cacheTTLFlag := flag.Int("cache-ttl", 60, "Cache TTL in minutes for trade API results (0 to disable)")
	noCacheFlag := flag.Bool("no-cache", false, "Disable trade API result caching")
	flag.Parse()

	// Get PoB code from argument or stdin (optional now)
	var pobCode string
	if flag.NArg() > 0 {
		pobCode = strings.TrimSpace(strings.Join(flag.Args(), ""))
	} else {
		// Check if stdin has data
		stat, _ := os.Stdin.Stat()
		if (stat.Mode() & os.ModeCharDevice) == 0 {
			data, err := io.ReadAll(os.Stdin)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error reading stdin: %v\n", err)
				os.Exit(1)
			}
			pobCode = strings.TrimSpace(string(data))
		}
	}

	// Build TUI config
	config := tui.Config{
		League:     *leagueFlag,
		MinValue:   *minValueFlag,
		CacheTTL:   *cacheTTLFlag,
		NoCache:    *noCacheFlag,
		InitialPoB: pobCode,
	}

	// Always launch TUI at build picker
	model := tui.NewModel(config)
	program := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "TUI error: %v\n", err)
		os.Exit(1)
	}
}
