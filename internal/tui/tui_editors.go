package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/konrad/pob-pricer/internal/models"
	"github.com/konrad/pob-pricer/internal/pricer"
	"github.com/konrad/pob-pricer/internal/trade"
)

// -- Mod editor update --

func (m Model) updateModEditor(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	rare := &m.rares[m.editingRareIdx]
	modCount := len(rare.Mods)

	switch msg.String() {
	case "esc":
		m.view = viewMain
		m.statusMsg = ""
		return m, nil

	case "q", "ctrl+c":
		return m, tea.Quit

	case "up", "k":
		m.modCursor--
		if m.modCursor < -2 {
			m.modCursor = -2
		}
		m.ensureModVisible()

	case "down", "j":
		m.modCursor++
		if m.modCursor >= modCount {
			m.modCursor = modCount - 1
		}
		if m.modCursor < -2 {
			m.modCursor = -2
		}
		m.ensureModVisible()

	case " ":
		if m.modCursor == -2 {
			// Cycle category
			rare.CategoryOverride = nextCategory(rare.Slot, rare.BaseType, rare.CategoryOverride)
		} else if m.modCursor == -1 {
			// Toggle base type
			rare.BaseTypeEnabled = !rare.BaseTypeEnabled
		} else if m.modCursor >= 0 && m.modCursor < modCount {
			// Toggle mod
			rare.Mods[m.modCursor].Enabled = !rare.Mods[m.modCursor].Enabled
		}

	case "a":
		for i := range rare.Mods {
			rare.Mods[i].Enabled = true
		}

	case "n":
		for i := range rare.Mods {
			rare.Mods[i].Enabled = false
		}

	case "+", "=":
		if m.minValuePercent < 100 {
			m.minValuePercent += 5
		}

	case "-", "_":
		if m.minValuePercent > 0 {
			m.minValuePercent -= 5
		}

	case "s":
		// Re-search with current mod selection
		if !m.pricerRef.TradeClient.StatsLoaded() {
			m.statusMsg = "Pricer still initializing, please wait..."
			return m, nil
		}
		m.statusMsg = "Searching..."
		rareIdx := m.editingRareIdx
		minMult := float64(m.minValuePercent) / 100.0
		item := *rare
		return m, func() tea.Msg {
			minP, maxP, tradeURL, _, err := m.pricerRef.TradeClient.SearchRareItem(item, minMult)
			return RarePricedMsg{Idx: rareIdx, MinPrice: minP, MaxPrice: maxP, TradeURL: tradeURL, Err: err}
		}

	case "t":
		// Toggle search mode between instant buyout and any
		current := m.pricerRef.TradeClient.GetSearchStatus()
		if current == "securable" {
			m.pricerRef.TradeClient.SetSearchStatus("any")
			m.statusMsg = "Search mode: Any status"
		} else {
			m.pricerRef.TradeClient.SetSearchStatus("securable")
			m.statusMsg = "Search mode: Instant buyout"
		}

	case "d":
		// Dump query JSON
		if !m.pricerRef.TradeClient.StatsLoaded() {
			m.statusMsg = "Pricer still initializing, please wait..."
			return m, nil
		}
		minMult := float64(m.minValuePercent) / 100.0
		jsonBytes, err := m.pricerRef.TradeClient.BuildRareQueryJSON(*rare, minMult)
		if err != nil {
			m.statusMsg = fmt.Sprintf("Error building query: %s", err)
			return m, nil
		}
		m.queryDumpJSON = string(jsonBytes)
		m.queryDumpScroll = 0
		m.view = viewQueryDump
		return m, nil
	}

	return m, nil
}

// -- Mod editor view --

func (m Model) viewModEditor() string {
	var b strings.Builder
	rare := m.rares[m.editingRareIdx]

	// Title
	title := modEditorTitle.Render(fmt.Sprintf(
		" Edit Search Mods ── %s (%s) ", rare.BaseType, rare.Slot))
	b.WriteString(title)
	b.WriteString("\n\n")

	// Item info
	if rare.Name != "" && rare.Name != rare.BaseType {
		b.WriteString(fmt.Sprintf("  Name: %s\n", rare.Name))
	}
	b.WriteString("\n")

	// Category row (cursor position -2)
	b.WriteString(fmt.Sprintf("  %s\n", groupHeaderStyle.Render("── Category ──")))
	{
		cursor := "  "
		if m.modCursor == -2 {
			cursor = cursorStyle.Render("> ")
		}
		autoCategory := trade.SlotToCategory(rare.Slot, rare.BaseType)
		displayCategory := rare.CategoryOverride
		if displayCategory == "" {
			displayCategory = autoCategory
		}
		if displayCategory == "" {
			displayCategory = "(none)"
		}
		label := displayCategory
		if rare.CategoryOverride == "" {
			label += " (auto)"
		} else {
			label += " (manual)"
		}
		b.WriteString(fmt.Sprintf("  %s%s\n", cursor, modEnabledStyle.Render(label)))
	}
	b.WriteString("\n")

	// Base type toggle (cursor position -1)
	b.WriteString(fmt.Sprintf("  %s\n", groupHeaderStyle.Render("── Base Type ──")))
	{
		cursor := "  "
		if m.modCursor == -1 {
			cursor = cursorStyle.Render("> ")
		}
		cb := checkboxOffStyle.Render("[ ]")
		style := modDisabledStyle
		if rare.BaseTypeEnabled {
			cb = checkboxOnStyle.Render("[x]")
			style = modEnabledStyle
		}
		b.WriteString(fmt.Sprintf("  %s%s %s\n", cursor, cb, style.Render(rare.BaseType)))
	}
	b.WriteString("\n")

	// Get mod match results for display
	var matchResults []trade.ModMatchResult
	if m.pricerRef != nil && m.pricerRef.TradeClient.StatsLoaded() {
		matchResults = m.pricerRef.TradeClient.MatchItemMods(rare)
	}

	// Render mods with group headers inline
	var lastType models.ModType
	for i, mod := range rare.Mods {
		// Print group header when mod type changes
		if mod.Type != lastType {
			label := modTypeLabel(mod.Type)
			b.WriteString(fmt.Sprintf("  %s\n", groupHeaderStyle.Render("── "+label+" ──")))
			lastType = mod.Type
		}

		cursor := "  "
		if m.modCursor == i {
			cursor = cursorStyle.Render("> ")
		}

		cb := checkboxOffStyle.Render("[ ]")
		style := modDisabledStyle
		if mod.Enabled {
			cb = checkboxOnStyle.Render("[x]")
			style = modEnabledStyle
		}

		text := mod.Text
		if len(mod.Values) > 0 {
			minVal := mod.Values[0] * float64(m.minValuePercent) / 100.0
			text = fmt.Sprintf("%s (min: %.0f)", mod.Text, minVal)
		}

		// Append match status
		matchSuffix := ""
		if mod.Enabled && len(matchResults) > i {
			mr := matchResults[i]
			if mr.Matched {
				matchSuffix = helpStyle.Render(fmt.Sprintf(" → %s", mr.StatID))
			} else {
				matchSuffix = errorStyle.Render(" [no match]")
			}
		}

		b.WriteString(fmt.Sprintf("  %s%s %s%s\n", cursor, cb, style.Render(text), matchSuffix))
	}

	b.WriteString("\n")

	// Min value slider
	sliderBar := renderSlider(m.minValuePercent)
	b.WriteString(fmt.Sprintf("  Min value multiplier: %s %d%%\n",
		sliderStyle.Render(sliderBar), m.minValuePercent))

	// Search mode
	modeLabel := "Instant buyout"
	if m.pricerRef.TradeClient.GetSearchStatus() == "any" {
		modeLabel = "Any status"
	}
	b.WriteString(fmt.Sprintf("  Search mode: %s\n", helpStyle.Render(modeLabel)))

	// Current price
	b.WriteString("\n")
	if rare.Priced {
		b.WriteString(fmt.Sprintf("  Current price: %s\n",
			priceStyle.Render(pricer.FormatPriceRange(rare.PriceMin, rare.PriceMax, m.divinePrice))))
	} else if rare.PriceError != "" {
		b.WriteString(fmt.Sprintf("  Price: %s\n", errorStyle.Render(rare.PriceError)))
	} else {
		b.WriteString("  Price: not yet searched\n")
	}

	// Trade URL
	if rare.TradeURL != "" {
		b.WriteString(fmt.Sprintf("  Trade: %s\n", helpStyle.Render(rare.TradeURL)))
	}

	// Status
	if m.statusMsg != "" {
		b.WriteString(fmt.Sprintf("\n  %s\n", m.statusMsg))
	}

	// Help
	b.WriteString("\n")
	b.WriteString(helpStyle.Render("  [space] toggle  [a] all  [n] none  [+/-] adjust min %  [t] mode  [s] search  [d] dump query  [esc] back"))
	b.WriteString("\n")

	return b.String()
}

// categoryOptionsForSlot returns the list of valid category values for cycling.
// The auto-detected value is always first, and "" (any) is always last.
func categoryOptionsForSlot(slot, baseType string) []string {
	auto := trade.SlotToCategory(slot, baseType)

	// Abyssal socket items are always jewels
	if strings.Contains(slot, "Abyssal Socket") {
		opts := []string{"jewel.abyss", "jewel", "jewel.cluster"}
		result := []string{auto}
		for _, o := range opts {
			if o != auto {
				result = append(result, o)
			}
		}
		return append(result, "")
	}

	if strings.HasPrefix(slot, "Jewel") {
		opts := []string{"jewel", "jewel.abyss", "jewel.cluster"}
		// Ensure auto-detected is first, deduplicate
		result := []string{auto}
		for _, o := range opts {
			if o != auto {
				result = append(result, o)
			}
		}
		return append(result, "")
	}

	if strings.HasPrefix(slot, "Weapon") {
		opts := []string{"weapon", "armour.shield", "armour.quiver"}
		result := []string{auto}
		for _, o := range opts {
			if o != auto {
				result = append(result, o)
			}
		}
		return append(result, "")
	}

	// For most slots: auto-detected and empty (any)
	if auto != "" {
		return []string{auto, ""}
	}
	return []string{""}
}

// nextCategory cycles to the next category option for the given slot.
// currentOverride is the current CategoryOverride value (empty = auto).
func nextCategory(slot, baseType, currentOverride string) string {
	opts := categoryOptionsForSlot(slot, baseType)
	if len(opts) <= 1 {
		return currentOverride
	}

	// Determine which value is currently active
	current := currentOverride
	if current == "" {
		current = trade.SlotToCategory(slot, baseType)
	}

	// Find current in opts and advance
	for i, o := range opts {
		if o == current {
			next := opts[(i+1)%len(opts)]
			// If next is the auto-detected value, clear the override
			if next == trade.SlotToCategory(slot, baseType) {
				return ""
			}
			return next
		}
	}

	// Not found — reset to auto
	return ""
}

// -- Query dump view --

func (m Model) updateQueryDump(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	lines := strings.Count(m.queryDumpJSON, "\n") + 1
	viewH := m.height - 4 // leave room for title + help

	switch msg.String() {
	case "esc", "d":
		m.view = viewModEditor
		return m, nil
	case "q", "ctrl+c":
		return m, tea.Quit
	case "up", "k":
		if m.queryDumpScroll > 0 {
			m.queryDumpScroll--
		}
	case "down", "j":
		if m.queryDumpScroll < lines-viewH {
			m.queryDumpScroll++
		}
	}
	return m, nil
}

func (m Model) viewQueryDumpView() string {
	var b strings.Builder

	title := modEditorTitle.Render(" Trade Query JSON ")
	b.WriteString(title)
	b.WriteString("\n\n")

	lines := strings.Split(m.queryDumpJSON, "\n")
	viewH := m.height - 6 // title + spacing + help
	if viewH < 1 {
		viewH = 1
	}

	end := m.queryDumpScroll + viewH
	if end > len(lines) {
		end = len(lines)
	}
	start := m.queryDumpScroll
	if start > len(lines) {
		start = len(lines)
	}

	for _, line := range lines[start:end] {
		b.WriteString("  ")
		b.WriteString(line)
		b.WriteString("\n")
	}

	// Padding
	rendered := end - start
	for rendered < viewH {
		b.WriteString("\n")
		rendered++
	}

	b.WriteString("\n")
	b.WriteString(helpStyle.Render("  [up/down] scroll  [esc] back  [q] quit"))
	b.WriteString("\n")

	return b.String()
}

// -- Unique editor update --

func (m Model) updateUniqueEditor(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.view = viewMain
		m.statusMsg = ""
		return m, nil
	case "q", "ctrl+c":
		return m, tea.Quit
	}
	return m, nil
}

// -- Unique editor view --

func (m Model) viewUniqueEditor() string {
	var b strings.Builder
	u := m.uniques[m.editingUniqueIdx]

	title := modEditorTitle.Render(fmt.Sprintf(" Unique Item ── %s ", u.Name))
	b.WriteString(title)
	b.WriteString("\n\n")

	b.WriteString(fmt.Sprintf("  Name:      %s\n", u.Name))
	b.WriteString(fmt.Sprintf("  Base Type: %s\n", u.BaseType))
	b.WriteString(fmt.Sprintf("  Slot:      %s\n", u.Slot))
	if u.Corrupted {
		b.WriteString(fmt.Sprintf("  Corrupted: %s\n", errorStyle.Render("Yes")))
	}
	if len(u.Influenced) > 0 {
		b.WriteString(fmt.Sprintf("  Influence: %s\n", strings.Join(u.Influenced, ", ")))
	}

	b.WriteString("\n")

	// Mods (read-only display)
	if len(u.Mods) > 0 {
		var lastType models.ModType
		for _, mod := range u.Mods {
			if mod.Type != lastType {
				label := modTypeLabel(mod.Type)
				b.WriteString(fmt.Sprintf("  %s\n", groupHeaderStyle.Render("── "+label+" ──")))
				lastType = mod.Type
			}
			b.WriteString(fmt.Sprintf("    %s\n", modEnabledStyle.Render(mod.Text)))
		}
		b.WriteString("\n")
	}

	// Price
	if u.Priced {
		b.WriteString(fmt.Sprintf("  Price: %s\n",
			priceStyle.Render(pricer.FormatPrice(u.PriceMin, m.divinePrice))))
	} else if u.PriceError != "" {
		b.WriteString(fmt.Sprintf("  Price: %s\n", errorStyle.Render(u.PriceError)))
	} else {
		b.WriteString("  Price: N/A\n")
	}

	// Trade URL
	if u.TradeURL != "" {
		b.WriteString(fmt.Sprintf("  poe.ninja: %s\n", helpStyle.Render(u.TradeURL)))
	}

	// Status
	if m.statusMsg != "" {
		b.WriteString(fmt.Sprintf("\n  %s\n", m.statusMsg))
	}

	b.WriteString("\n")
	b.WriteString(helpStyle.Render("  [esc] back  [q] quit"))
	b.WriteString("\n")

	return b.String()
}

// -- Gem editor update --

func (m Model) updateGemEditor(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	gem := &m.gems[m.editingGemIdx]

	switch msg.String() {
	case "esc":
		m.view = viewMain
		m.statusMsg = ""
		return m, nil

	case "q", "ctrl+c":
		return m, tea.Quit

	case "up", "k":
		m.gemEditorCursor--
		if m.gemEditorCursor < 0 {
			m.gemEditorCursor = 0
		}

	case "down", "j":
		m.gemEditorCursor++
		if m.gemEditorCursor > 1 {
			m.gemEditorCursor = 1
		}

	case "+", "=":
		if m.gemEditorCursor == 0 {
			// Increase min level
			if gem.SearchLevel < 21 {
				gem.SearchLevel++
			}
		} else {
			// Increase min quality
			if gem.SearchQuality < 23 {
				gem.SearchQuality++
			}
		}

	case "-", "_":
		if m.gemEditorCursor == 0 {
			// Decrease min level
			if gem.SearchLevel > 1 {
				gem.SearchLevel--
			}
		} else {
			// Decrease min quality
			if gem.SearchQuality > 0 {
				gem.SearchQuality--
			}
		}

	case "s":
		// Re-price gem with current search level/quality
		m.statusMsg = "Searching poe.ninja..."
		gemIdx := m.editingGemIdx
		gemCopy := *gem
		return m, func() tea.Msg {
			m.pricerRef.PriceGem(&gemCopy)
			return GemRepricedMsg{
				Idx:      gemIdx,
				Price:    gemCopy.Price,
				TradeURL: gemCopy.TradeURL,
				Found:    gemCopy.Priced,
			}
		}
	}

	return m, nil
}

// -- Gem editor view --

func (m Model) viewGemEditor() string {
	var b strings.Builder
	gem := m.gems[m.editingGemIdx]

	title := modEditorTitle.Render(fmt.Sprintf(" Gem Editor ── %s ", gem.Name))
	b.WriteString(title)
	b.WriteString("\n\n")

	b.WriteString(fmt.Sprintf("  Name:    %s\n", gem.Name))
	b.WriteString(fmt.Sprintf("  Group:   %s\n", gem.Group))
	b.WriteString(fmt.Sprintf("  PoB:     Level %d / Quality %d\n", gem.Level, gem.Quality))

	b.WriteString("\n")
	b.WriteString(fmt.Sprintf("  %s\n", groupHeaderStyle.Render("── Search Parameters ──")))

	// Min Level (cursor 0)
	{
		cursor := "  "
		if m.gemEditorCursor == 0 {
			cursor = cursorStyle.Render("> ")
		}
		b.WriteString(fmt.Sprintf("  %s Min Level:   %s\n", cursor,
			sliderStyle.Render(fmt.Sprintf("[%d]", gem.SearchLevel))))
	}

	// Min Quality (cursor 1)
	{
		cursor := "  "
		if m.gemEditorCursor == 1 {
			cursor = cursorStyle.Render("> ")
		}
		b.WriteString(fmt.Sprintf("  %s Min Quality: %s\n", cursor,
			sliderStyle.Render(fmt.Sprintf("[%d]", gem.SearchQuality))))
	}

	b.WriteString("\n")

	// Price
	if gem.Priced {
		b.WriteString(fmt.Sprintf("  Price: %s\n",
			priceStyle.Render(pricer.FormatPrice(gem.Price, m.divinePrice))))
	} else if gem.PriceError != "" {
		b.WriteString(fmt.Sprintf("  Price: %s\n", errorStyle.Render(gem.PriceError)))
	} else {
		b.WriteString("  Price: N/A\n")
	}

	// Trade URL
	if gem.TradeURL != "" {
		b.WriteString(fmt.Sprintf("  poe.ninja: %s\n", helpStyle.Render(gem.TradeURL)))
	}

	// Status
	if m.statusMsg != "" {
		b.WriteString(fmt.Sprintf("\n  %s\n", m.statusMsg))
	}

	b.WriteString("\n")
	b.WriteString(helpStyle.Render("  [+/-] adjust value  [s] search  [esc] back  [q] quit"))
	b.WriteString("\n")

	return b.String()
}
