package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/konrad/pob-pricer/internal/models"
	"github.com/konrad/pob-pricer/internal/pricer"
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
		if m.modCursor < -1 {
			m.modCursor = -1
		}
		m.ensureModVisible()

	case "down", "j":
		m.modCursor++
		if m.modCursor >= modCount {
			m.modCursor = modCount - 1
		}
		if m.modCursor < -1 {
			m.modCursor = -1
		}
		m.ensureModVisible()

	case " ":
		if m.modCursor == -1 {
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

		b.WriteString(fmt.Sprintf("  %s%s %s\n", cursor, cb, style.Render(text)))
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
	b.WriteString(helpStyle.Render("  [space] toggle  [a] all  [n] none  [+/-] adjust min %  [t] mode  [s] search  [esc] back"))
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
