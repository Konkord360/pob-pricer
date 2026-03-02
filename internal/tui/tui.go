package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/konrad/pob-pricer/internal/models"
	"github.com/konrad/pob-pricer/internal/pricer"
)

// -- Styles --

var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("205")).
			Background(lipgloss.Color("235")).
			Padding(0, 1)

	groupHeaderStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("39"))

	subtotalStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("243"))

	selectedStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("170"))

	priceStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("226"))

	errorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("196"))

	totalStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("46"))

	helpStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("243"))

	checkboxOn  = lipgloss.NewStyle().Foreground(lipgloss.Color("46")).Render("[x]")
	checkboxOff = lipgloss.NewStyle().Foreground(lipgloss.Color("243")).Render("[ ]")

	cursorStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("205")).Bold(true)

	modEditorTitle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("213")).
			Background(lipgloss.Color("235")).
			Padding(0, 1)

	modEnabledStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("255"))

	modDisabledStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("240"))

	sliderStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("39"))
)

// -- Views --

type viewMode int

const (
	viewMain viewMode = iota
	viewModEditor
	viewUniqueEditor
	viewGemEditor
)

// -- Flat list items for navigation --

type listItemType int

const (
	itemTypeGemHeader listItemType = iota
	itemTypeGem
	itemTypeUniqueHeader
	itemTypeUnique
	itemTypeRareHeader
	itemTypeRare
)

type listItem struct {
	Type    listItemType
	GemIdx  int // Index into gems slice
	ItemIdx int // Index into uniques/rares slice
}

// -- Model --

// Model is the top-level BubbleTea model.
type Model struct {
	// Data
	gems    []models.Gem
	uniques []models.Item
	rares   []models.Item

	// Pricing
	divinePrice float64
	league      string
	pricerRef   *pricer.Pricer

	// Main view state
	view       viewMode
	flatList   []listItem
	cursor     int
	scrollTop  int
	viewHeight int

	// Mod editor state (rares)
	editingRareIdx  int
	modCursor       int
	modScrollTop    int
	minValuePercent int // 0-100

	// Unique editor state
	editingUniqueIdx int

	// Gem editor state
	editingGemIdx   int
	gemEditorCursor int // 0 = min level, 1 = min quality

	// Status messages
	statusMsg string

	// Terminal size
	width  int
	height int
}

// NewModel creates a new TUI model with pricing data.
func NewModel(gems []models.Gem, uniques []models.Item, rares []models.Item, divinePrice float64, league string, p *pricer.Pricer) Model {
	m := Model{
		gems:            gems,
		uniques:         uniques,
		rares:           rares,
		divinePrice:     divinePrice,
		league:          league,
		pricerRef:       p,
		view:            viewMain,
		minValuePercent: 80,
		width:           80,
		height:          40,
	}
	m.buildFlatList()
	return m
}

// buildFlatList creates a flat navigation list from the grouped data.
func (m *Model) buildFlatList() {
	m.flatList = nil

	if len(m.gems) > 0 {
		m.flatList = append(m.flatList, listItem{Type: itemTypeGemHeader})
		for i := range m.gems {
			m.flatList = append(m.flatList, listItem{Type: itemTypeGem, GemIdx: i})
		}
	}

	if len(m.uniques) > 0 {
		m.flatList = append(m.flatList, listItem{Type: itemTypeUniqueHeader})
		for i := range m.uniques {
			m.flatList = append(m.flatList, listItem{Type: itemTypeUnique, ItemIdx: i})
		}
	}

	if len(m.rares) > 0 {
		m.flatList = append(m.flatList, listItem{Type: itemTypeRareHeader})
		for i := range m.rares {
			m.flatList = append(m.flatList, listItem{Type: itemTypeRare, ItemIdx: i})
		}
	}
}

// -- Messages --

// RarePricedMsg is sent when a rare item has been re-priced.
type RarePricedMsg struct {
	Idx      int
	MinPrice float64
	MaxPrice float64
	TradeURL string
	Err      error
}

// GemRepricedMsg is sent when a gem has been re-priced via the gem editor.
type GemRepricedMsg struct {
	Idx      int
	Price    float64
	TradeURL string
	Found    bool
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return tea.WindowSize()
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.viewHeight = m.height - 6 // Reserve space for header/footer
		return m, nil

	case RarePricedMsg:
		if msg.Idx >= 0 && msg.Idx < len(m.rares) {
			if msg.Err != nil {
				m.rares[msg.Idx].PriceError = msg.Err.Error()
				m.rares[msg.Idx].Priced = false
				m.statusMsg = fmt.Sprintf("Error: %s", msg.Err.Error())
			} else {
				m.rares[msg.Idx].PriceMin = msg.MinPrice
				m.rares[msg.Idx].PriceMax = msg.MaxPrice
				m.rares[msg.Idx].Priced = true
				m.rares[msg.Idx].PriceError = ""
				m.rares[msg.Idx].TradeURL = msg.TradeURL
				m.statusMsg = fmt.Sprintf("Updated price for %s", m.rares[msg.Idx].BaseType)
			}
		}
		return m, nil

	case GemRepricedMsg:
		if msg.Idx >= 0 && msg.Idx < len(m.gems) {
			if msg.Found {
				m.gems[msg.Idx].Price = msg.Price
				m.gems[msg.Idx].Priced = true
				m.gems[msg.Idx].PriceError = ""
				m.gems[msg.Idx].TradeURL = msg.TradeURL
				m.statusMsg = fmt.Sprintf("Updated price for %s", m.gems[msg.Idx].Name)
			} else {
				m.gems[msg.Idx].PriceError = fmt.Sprintf("not found for %d/%d",
					m.gems[msg.Idx].SearchLevel, m.gems[msg.Idx].SearchQuality)
				m.gems[msg.Idx].Priced = false
				m.statusMsg = fmt.Sprintf("No price found for %s at %d/%d",
					m.gems[msg.Idx].Name, m.gems[msg.Idx].SearchLevel, m.gems[msg.Idx].SearchQuality)
			}
		}
		return m, nil

	case tea.KeyMsg:
		switch m.view {
		case viewModEditor:
			return m.updateModEditor(msg)
		case viewUniqueEditor:
			return m.updateUniqueEditor(msg)
		case viewGemEditor:
			return m.updateGemEditor(msg)
		default:
			return m.updateMainView(msg)
		}
	}

	return m, nil
}

// -- Main view update --

func (m Model) updateMainView(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit

	case "up", "k":
		m.cursor--
		if m.cursor < 0 {
			m.cursor = 0
		}
		// Skip headers
		if m.cursor < len(m.flatList) && isHeader(m.flatList[m.cursor]) {
			m.cursor--
			if m.cursor < 0 {
				m.cursor = 1 // Jump to first item after header
			}
		}
		m.ensureVisible()

	case "down", "j":
		m.cursor++
		if m.cursor >= len(m.flatList) {
			m.cursor = len(m.flatList) - 1
		}
		// Skip headers
		if m.cursor < len(m.flatList) && isHeader(m.flatList[m.cursor]) {
			m.cursor++
			if m.cursor >= len(m.flatList) {
				m.cursor = len(m.flatList) - 1
			}
		}
		m.ensureVisible()

	case " ":
		// Toggle inclusion
		if m.cursor >= 0 && m.cursor < len(m.flatList) {
			item := m.flatList[m.cursor]
			switch item.Type {
			case itemTypeGem:
				m.gems[item.GemIdx].Included = !m.gems[item.GemIdx].Included
			case itemTypeUnique:
				m.uniques[item.ItemIdx].Included = !m.uniques[item.ItemIdx].Included
			case itemTypeRare:
				m.rares[item.ItemIdx].Included = !m.rares[item.ItemIdx].Included
			}
		}

	case "a":
		// Select all
		for i := range m.gems {
			m.gems[i].Included = true
		}
		for i := range m.uniques {
			m.uniques[i].Included = true
		}
		for i := range m.rares {
			m.rares[i].Included = true
		}

	case "n":
		// Select none
		for i := range m.gems {
			m.gems[i].Included = false
		}
		for i := range m.uniques {
			m.uniques[i].Included = false
		}
		for i := range m.rares {
			m.rares[i].Included = false
		}

	case "e":
		// Open editor for the selected item
		if m.cursor >= 0 && m.cursor < len(m.flatList) {
			item := m.flatList[m.cursor]
			switch item.Type {
			case itemTypeRare:
				m.editingRareIdx = item.ItemIdx
				m.modCursor = -1
				m.modScrollTop = 0
				m.view = viewModEditor
				m.statusMsg = ""
			case itemTypeUnique:
				m.editingUniqueIdx = item.ItemIdx
				m.view = viewUniqueEditor
				m.statusMsg = ""
			case itemTypeGem:
				m.editingGemIdx = item.GemIdx
				m.gemEditorCursor = 0
				m.view = viewGemEditor
				m.statusMsg = ""
			}
		}
	}

	return m, nil
}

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

// -- Scroll helpers --

func (m *Model) ensureVisible() {
	if m.cursor < m.scrollTop {
		m.scrollTop = m.cursor
	}
	if m.cursor >= m.scrollTop+m.viewHeight {
		m.scrollTop = m.cursor - m.viewHeight + 1
	}
}

func (m *Model) ensureModVisible() {
	modViewHeight := m.height - 12
	if m.modCursor < m.modScrollTop {
		m.modScrollTop = m.modCursor
	}
	if m.modCursor >= m.modScrollTop+modViewHeight {
		m.modScrollTop = m.modCursor - modViewHeight + 1
	}
}

func isHeader(item listItem) bool {
	return item.Type == itemTypeGemHeader || item.Type == itemTypeUniqueHeader || item.Type == itemTypeRareHeader
}

// -- View rendering --

// View implements tea.Model.
func (m Model) View() string {
	switch m.view {
	case viewModEditor:
		return m.viewModEditor()
	case viewUniqueEditor:
		return m.viewUniqueEditor()
	case viewGemEditor:
		return m.viewGemEditor()
	default:
		return m.viewMain()
	}
}

func (m Model) viewMain() string {
	var b strings.Builder

	// Title bar
	title := titleStyle.Render(fmt.Sprintf(" PoB Build Pricer   League: %s ", m.league))
	b.WriteString(title)
	b.WriteString("\n\n")

	// Calculate totals
	totals := pricer.CalculateTotals(m.gems, m.uniques, m.rares)

	// Render visible items
	visibleEnd := m.scrollTop + m.viewHeight
	if visibleEnd > len(m.flatList) {
		visibleEnd = len(m.flatList)
	}

	for i := m.scrollTop; i < visibleEnd; i++ {
		item := m.flatList[i]
		isCursor := i == m.cursor

		line := m.renderMainLine(item, isCursor, totals)
		b.WriteString(line)
		b.WriteString("\n")
	}

	// Padding
	rendered := visibleEnd - m.scrollTop
	for rendered < m.viewHeight {
		b.WriteString("\n")
		rendered++
	}

	// Total bar
	b.WriteString("\n")
	totalLine := totalStyle.Render(fmt.Sprintf(
		" TOTAL: %s ",
		pricer.FormatPrice(totals.GrandTotal, m.divinePrice),
	))
	b.WriteString(totalLine)
	b.WriteString("\n")

	// Status / help
	if m.statusMsg != "" {
		b.WriteString(helpStyle.Render(m.statusMsg))
		b.WriteString("\n")
	}
	b.WriteString(helpStyle.Render(" [space] toggle  [a] all  [n] none  [e] edit item  [q] quit"))
	b.WriteString("\n")

	return b.String()
}

func (m Model) renderMainLine(item listItem, isCursor bool, totals models.PriceResult) string {
	cursor := "  "
	if isCursor {
		cursor = cursorStyle.Render("> ")
	}

	switch item.Type {
	case itemTypeGemHeader:
		sub := pricer.FormatPrice(totals.GemTotal, m.divinePrice)
		return groupHeaderStyle.Render(fmt.Sprintf(
			"── Gems (%d) ─── Subtotal: %s", len(m.gems), sub))

	case itemTypeGem:
		g := m.gems[item.GemIdx]
		cb := checkboxOff
		if g.Included {
			cb = checkboxOn
		}
		name := fmt.Sprintf("%s (%d/%d)", g.Name, g.Level, g.Quality)
		price := "N/A"
		if g.Priced {
			price = priceStyle.Render(pricer.FormatPrice(g.Price, m.divinePrice))
		} else if g.PriceError != "" {
			price = errorStyle.Render(g.PriceError)
		}
		// Right-align price
		nameWidth := m.width - 20
		if nameWidth < 30 {
			nameWidth = 30
		}
		return fmt.Sprintf("%s%s %-*s %s", cursor, cb, nameWidth, name, price)

	case itemTypeUniqueHeader:
		sub := pricer.FormatPrice(totals.UniqueTotal, m.divinePrice)
		return groupHeaderStyle.Render(fmt.Sprintf(
			"── Uniques (%d) ─── Subtotal: %s", len(m.uniques), sub))

	case itemTypeUnique:
		u := m.uniques[item.ItemIdx]
		cb := checkboxOff
		if u.Included {
			cb = checkboxOn
		}
		name := fmt.Sprintf("%s (%s)", u.Name, u.Slot)
		price := "N/A"
		if u.Priced {
			price = priceStyle.Render(pricer.FormatPrice(u.PriceMin, m.divinePrice))
		} else if u.PriceError != "" {
			price = errorStyle.Render(u.PriceError)
		}
		nameWidth := m.width - 20
		if nameWidth < 30 {
			nameWidth = 30
		}
		return fmt.Sprintf("%s%s %-*s %s", cursor, cb, nameWidth, name, price)

	case itemTypeRareHeader:
		sub := pricer.FormatPriceRange(totals.RareMinTotal, totals.RareMaxTotal, m.divinePrice)
		return groupHeaderStyle.Render(fmt.Sprintf(
			"── Rares (%d) ─── Subtotal: %s", len(m.rares), sub))

	case itemTypeRare:
		r := m.rares[item.ItemIdx]
		cb := checkboxOff
		if r.Included {
			cb = checkboxOn
		}
		name := fmt.Sprintf("%s (%s)", r.BaseType, r.Slot)
		price := "N/A"
		if r.Priced {
			price = priceStyle.Render(pricer.FormatPriceRange(r.PriceMin, r.PriceMax, m.divinePrice))
		} else if r.PriceError != "" {
			price = errorStyle.Render(r.PriceError)
		}
		nameWidth := m.width - 20
		if nameWidth < 30 {
			nameWidth = 30
		}
		return fmt.Sprintf("%s%s %-*s %s", cursor, cb, nameWidth, name, price)
	}

	return ""
}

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
		cb := checkboxOff
		style := modDisabledStyle
		if rare.BaseTypeEnabled {
			cb = checkboxOn
			style = modEnabledStyle
		}
		b.WriteString(fmt.Sprintf("  %s%s %s\n", cursor, cb, style.Render(rare.BaseType)))
	}
	b.WriteString("\n")

	// Render mods with group headers inline
	// modCursor indexes directly into rare.Mods (0 to len-1)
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

		cb := checkboxOff
		style := modDisabledStyle
		if mod.Enabled {
			cb = checkboxOn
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

// modTypeLabel returns a human-readable label for a mod type.
func modTypeLabel(t models.ModType) string {
	switch t {
	case models.ModTypeImplicit:
		return "Implicit Mods"
	case models.ModTypeExplicit:
		return "Explicit Mods"
	case models.ModTypeCrafted:
		return "Crafted Mods"
	case models.ModTypeFractured:
		return "Fractured Mods"
	case models.ModTypeEnchant:
		return "Enchant Mods"
	case models.ModTypeSynthesis:
		return "Synthesis Mods"
	case models.ModTypeCrucible:
		return "Crucible Mods"
	default:
		return string(t) + " Mods"
	}
}

// renderSlider renders a visual slider bar.
func renderSlider(percent int) string {
	total := 20
	filled := percent * total / 100
	if filled > total {
		filled = total
	}
	if filled < 0 {
		filled = 0
	}
	return "[" + strings.Repeat("=", filled) + strings.Repeat(" ", total-filled) + "]"
}
