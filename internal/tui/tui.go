package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/konrad/pob-pricer/internal/builds"
	"github.com/konrad/pob-pricer/internal/cache"
	"github.com/konrad/pob-pricer/internal/models"
	"github.com/konrad/pob-pricer/internal/pob"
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

	checkboxOnStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("46"))
	checkboxOffStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("243"))

	cursorStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("205")).Bold(true)

	cursorRowBg = lipgloss.Color("240")

	dotStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("238"))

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

	buildPickerStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("86"))

	dimStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("243"))

	loadingStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("226"))
)

// bgIf adds the cursor row background to a style when the row is under the cursor.
func bgIf(s lipgloss.Style, cursor bool) lipgloss.Style {
	if cursor {
		return s.Background(cursorRowBg)
	}
	return s
}

// -- Views --

type viewMode int

const (
	viewBuildPicker viewMode = iota
	viewBuildName
	viewLoadoutPicker
	viewLoading
	viewMain
	viewModEditor
	viewUniqueEditor
	viewGemEditor
	viewLeagueInput
	viewQueryDump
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

// PricingProgressMsg is sent during async pricing to report status.
type PricingProgressMsg struct {
	Text string
}

// PricingDoneMsg is sent when async pricing completes.
type PricingDoneMsg struct {
	Gems        []models.Gem
	Uniques     []models.Item
	Rares       []models.Item
	DivinePrice float64
	League      string
	Pricer      *pricer.Pricer
	Err         error
}

// BuildsLoadedMsg is sent when the build list has been loaded from disk.
type BuildsLoadedMsg struct {
	Builds []builds.SavedBuild
	Err    error
}

// PricerReadyMsg is sent when background pricer initialization completes.
type PricerReadyMsg struct {
	Pricer *pricer.Pricer
	Err    error
}

// PoBDecodedMsg is sent after decoding a PoB export and extracting set metadata.
type PoBDecodedMsg struct {
	XML            string
	ItemSets       []pob.SetInfo
	SkillSets      []pob.SetInfo
	ActiveItemSet  int
	ActiveSkillSet int
	Err            error
}

// RefreshDoneMsg is sent when a price refresh completes (re-prices all items
// using current configuration without re-parsing the PoB code).
type RefreshDoneMsg struct {
	Gems        []models.Gem
	Uniques     []models.Item
	Rares       []models.Item
	DivinePrice float64
	Err         error
}

// -- Config holds flags passed from main --

type Config struct {
	League     string
	MinValue   int
	CacheTTL   int
	NoCache    bool
	InitialPoB string // PoB code passed as CLI arg
}

// -- Model --

// Model is the top-level BubbleTea model.
type Model struct {
	// Config
	config Config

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

	// Query dump state
	queryDumpJSON   string
	queryDumpScroll int

	// Unique editor state
	editingUniqueIdx int

	// Gem editor state
	editingGemIdx   int
	gemEditorCursor int // 0 = min level, 1 = min quality

	// Build picker state
	savedBuilds      []builds.SavedBuild
	buildCursor      int
	pobInput         textinput.Model
	nameInput        textinput.Model
	leagueInput      textinput.Model
	pendingPoB       string
	currentBuildName string

	// Loadout picker state
	decodedXML       string        // stored after decode so re-parse is free
	availItemSets    []pob.SetInfo // item sets from the PoB export
	availSkillSets   []pob.SetInfo // skill sets from the PoB export
	activeItemSetID  int           // selected item set ID
	activeSkillSetID int           // selected skill set ID
	loadoutCursor    int           // 0 = gear row, 1 = skill row
	loadoutItemIdx   int           // index into availItemSets
	loadoutSkillIdx  int           // index into availSkillSets

	// Loading state
	loadingMsgs []string

	// Status messages
	statusMsg string

	// Terminal size
	width  int
	height int
}

// NewModel creates a new TUI model starting at the build picker.
func NewModel(config Config) Model {
	pi := textinput.New()
	pi.Placeholder = "Paste PoB export code here..."
	pi.CharLimit = 100000
	pi.Width = 60
	pi.Focus()

	ni := textinput.New()
	ni.Placeholder = "Enter a name for this build..."
	ni.CharLimit = 100
	ni.Width = 40

	li := textinput.New()
	li.Placeholder = "e.g. Standard, Settlers of Kalguur"
	li.CharLimit = 100
	li.Width = 40

	m := Model{
		config:          config,
		view:            viewBuildPicker,
		minValuePercent: config.MinValue,
		width:           80,
		height:          40,
		pobInput:        pi,
		nameInput:       ni,
		leagueInput:     li,
	}
	return m
}

// NewModelWithData creates a model pre-loaded with pricing data (used when restoring from cache).
func NewModelWithData(gems []models.Gem, uniques []models.Item, rares []models.Item, divinePrice float64, league string, p *pricer.Pricer, buildName string, config Config) Model {
	m := NewModel(config)
	m.gems = gems
	m.uniques = uniques
	m.rares = rares
	m.divinePrice = divinePrice
	m.league = league
	m.pricerRef = p
	m.view = viewMain
	m.currentBuildName = buildName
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

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{tea.WindowSize(), m.pobInput.Focus()}

	// Load saved builds
	cmds = append(cmds, loadBuildsCmd())

	// If a PoB code was passed as CLI arg, auto-submit it
	if m.config.InitialPoB != "" {
		cmds = append(cmds, func() tea.Msg {
			return autoSubmitPoBMsg{code: m.config.InitialPoB}
		})
	}

	return tea.Batch(cmds...)
}

// autoSubmitPoBMsg is sent when a PoB code was provided via CLI arg.
type autoSubmitPoBMsg struct {
	code string
}

func loadBuildsCmd() tea.Cmd {
	return func() tea.Msg {
		blds, err := builds.ListBuilds()
		return BuildsLoadedMsg{Builds: blds, Err: err}
	}
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.viewHeight = m.height - 6
		return m, nil

	case BuildsLoadedMsg:
		if msg.Err == nil {
			m.savedBuilds = msg.Builds
		}
		return m, nil

	case PricerReadyMsg:
		if msg.Err != nil {
			m.statusMsg = fmt.Sprintf("Pricer init warning: %s", msg.Err.Error())
		} else {
			m.pricerRef = msg.Pricer
			m.statusMsg = ""
		}
		return m, nil

	case PoBDecodedMsg:
		if msg.Err != nil {
			m.loadingMsgs = append(m.loadingMsgs, fmt.Sprintf("Error: %s", msg.Err.Error()))
			m.statusMsg = msg.Err.Error()
			m.view = viewBuildPicker
			m.pobInput.Focus()
			return m, m.pobInput.Focus()
		}
		m.decodedXML = msg.XML
		m.availItemSets = msg.ItemSets
		m.availSkillSets = msg.SkillSets
		m.activeItemSetID = msg.ActiveItemSet
		m.activeSkillSetID = msg.ActiveSkillSet

		// If single loadout (or no sets), skip picker
		if len(m.availItemSets) <= 1 && len(m.availSkillSets) <= 1 {
			// Auto-select the only set (or default)
			if len(m.availItemSets) == 1 {
				m.activeItemSetID = m.availItemSets[0].ID
			}
			if len(m.availSkillSets) == 1 {
				m.activeSkillSetID = m.availSkillSets[0].ID
			}
			m.loadingMsgs = []string{"Starting pricing..."}
			m.view = viewLoading
			return m, m.startPricingFromXMLCmd()
		}

		// Multiple sets — show the loadout picker
		// Set initial indices to match the active set IDs
		m.loadoutItemIdx = 0
		for i, s := range m.availItemSets {
			if s.ID == m.activeItemSetID {
				m.loadoutItemIdx = i
				break
			}
		}
		m.loadoutSkillIdx = 0
		for i, s := range m.availSkillSets {
			if s.ID == m.activeSkillSetID {
				m.loadoutSkillIdx = i
				break
			}
		}
		m.loadoutCursor = 0
		m.view = viewLoadoutPicker
		return m, nil

	case autoSubmitPoBMsg:
		m.pendingPoB = strings.TrimSpace(msg.code)
		m.view = viewBuildName
		m.nameInput.SetValue("")
		m.nameInput.Focus()
		return m, m.nameInput.Focus()

	case PricingProgressMsg:
		m.loadingMsgs = append(m.loadingMsgs, msg.Text)
		return m, nil

	case PricingDoneMsg:
		if msg.Err != nil {
			m.loadingMsgs = append(m.loadingMsgs, fmt.Sprintf("Error: %s", msg.Err.Error()))
			m.statusMsg = msg.Err.Error()
			// Go back to build picker after error
			m.view = viewBuildPicker
			m.pobInput.Focus()
			return m, m.pobInput.Focus()
		}
		m.gems = msg.Gems
		m.uniques = msg.Uniques
		m.rares = msg.Rares
		m.divinePrice = msg.DivinePrice
		m.league = msg.League
		m.pricerRef = msg.Pricer
		m.buildFlatList()
		m.cursor = 0
		m.scrollTop = 0
		m.view = viewMain

		// Save build with cached results
		m.saveBuild()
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

	case RefreshDoneMsg:
		if msg.Err != nil {
			m.statusMsg = fmt.Sprintf("Refresh failed: %s", msg.Err.Error())
			m.view = viewMain
			return m, nil
		}
		m.gems = msg.Gems
		m.uniques = msg.Uniques
		m.rares = msg.Rares
		m.divinePrice = msg.DivinePrice
		m.buildFlatList()
		// Clamp cursor in case the list changed size
		if m.cursor >= len(m.flatList) {
			m.cursor = len(m.flatList) - 1
		}
		if m.cursor < 0 {
			m.cursor = 0
		}
		m.view = viewMain
		m.statusMsg = "Prices refreshed."
		// Auto-save after refresh
		m.saveBuild()
		return m, nil

	case tea.KeyMsg:
		switch m.view {
		case viewBuildPicker:
			return m.updateBuildPicker(msg)
		case viewBuildName:
			return m.updateBuildName(msg)
		case viewLoadoutPicker:
			return m.updateLoadoutPicker(msg)
		case viewLoading:
			return m.updateLoading(msg)
		case viewModEditor:
			return m.updateModEditor(msg)
		case viewUniqueEditor:
			return m.updateUniqueEditor(msg)
		case viewGemEditor:
			return m.updateGemEditor(msg)
		case viewLeagueInput:
			return m.updateLeagueInput(msg)
		case viewQueryDump:
			return m.updateQueryDump(msg)
		default:
			return m.updateMainView(msg)
		}
	}

	// Pass through to textinput models if in relevant views
	switch m.view {
	case viewBuildPicker:
		var cmd tea.Cmd
		m.pobInput, cmd = m.pobInput.Update(msg)
		return m, cmd
	case viewBuildName:
		var cmd tea.Cmd
		m.nameInput, cmd = m.nameInput.Update(msg)
		return m, cmd
	case viewLeagueInput:
		var cmd tea.Cmd
		m.leagueInput, cmd = m.leagueInput.Update(msg)
		return m, cmd
	}

	return m, nil
}

// saveBuild persists the current build state (items, prices, configuration) to disk.
func (m Model) saveBuild() {
	if m.currentBuildName == "" {
		return
	}
	sb := builds.SavedBuild{
		Name:             m.currentBuildName,
		PoBCode:          m.pendingPoB,
		CreatedAt:        time.Now(),
		ActiveItemSetID:  m.activeItemSetID,
		ActiveSkillSetID: m.activeSkillSetID,
		CachedResult: &builds.CachedPriceResult{
			Gems:        m.gems,
			Uniques:     m.uniques,
			Rares:       m.rares,
			DivinePrice: m.divinePrice,
			League:      m.league,
			PricedAt:    time.Now(),
		},
	}
	_ = builds.SaveBuild(sb) // best-effort
}

// -- Main view update --

func (m Model) updateMainView(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit

	case "b":
		// Back to build picker
		m.view = viewBuildPicker
		m.statusMsg = ""
		m.pobInput.SetValue("")
		m.pobInput.Focus()
		// Refresh saved builds
		return m, tea.Batch(m.pobInput.Focus(), loadBuildsCmd())

	case "s":
		// Save current build state to disk
		m.saveBuild()
		if m.currentBuildName != "" {
			m.statusMsg = "Build saved."
		} else {
			m.statusMsg = "No build name — nothing to save."
		}

	case "r":
		// Refresh all prices with current item configuration
		if m.pricerRef == nil || !m.pricerRef.TradeClient.StatsLoaded() {
			m.statusMsg = "Pricer still initializing, please wait..."
			return m, nil
		}
		m.view = viewLoading
		m.loadingMsgs = []string{"Refreshing prices..."}
		m.statusMsg = ""
		return m, m.refreshPricingCmd()

	case "L":
		// Switch league
		m.leagueInput.SetValue(m.league)
		m.leagueInput.Focus()
		m.view = viewLeagueInput
		m.statusMsg = ""
		return m, m.leagueInput.Focus()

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
	case viewBuildPicker:
		return m.viewBuildPickerView()
	case viewBuildName:
		return m.viewBuildNameView()
	case viewLoadoutPicker:
		return m.viewLoadoutPickerView()
	case viewLoading:
		return m.viewLoadingView()
	case viewModEditor:
		return m.viewModEditor()
	case viewUniqueEditor:
		return m.viewUniqueEditor()
	case viewGemEditor:
		return m.viewGemEditor()
	case viewLeagueInput:
		return m.viewLeagueInputView()
	case viewQueryDump:
		return m.viewQueryDumpView()
	default:
		return m.viewMainView()
	}
}

func (m Model) viewMainView() string {
	var b strings.Builder

	// Title bar
	buildInfo := ""
	if m.currentBuildName != "" {
		buildInfo = fmt.Sprintf("  Build: %s", m.currentBuildName)
	}
	// Show active loadout name when there are multiple sets
	loadoutInfo := ""
	if len(m.availItemSets) > 1 {
		for _, s := range m.availItemSets {
			if s.ID == m.activeItemSetID {
				loadoutInfo = fmt.Sprintf("  Loadout: %s", s.Title)
				break
			}
		}
	}
	title := titleStyle.Render(fmt.Sprintf(" PoB Build Pricer   League: %s%s%s ", m.league, buildInfo, loadoutInfo))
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
	b.WriteString(helpStyle.Render(" [space] toggle  [a] all  [n] none  [e] edit item  [s] save  [r] refresh  [L] league  [b] builds  [q] quit"))
	b.WriteString("\n")

	return b.String()
}

// dotLeaderLine builds a line with the name on the left, price on the right,
// and dot leaders filling the gap between them for readability.
// prefix is the already-rendered cursor+checkbox string, prefixLen is its
// visible character width (excluding ANSI codes). When isCursor is true,
// the background color is applied to every segment so the highlight spans
// the full row without being broken by inner ANSI resets.
func dotLeaderLine(prefix string, prefixLen int, name, price string, priceLen, totalWidth int, isCursor bool) string {
	bgPlain := lipgloss.NewStyle()
	if isCursor {
		bgPlain = bgPlain.Background(cursorRowBg)
	}

	// We want: prefix + " " + name + " " + dots + " " + price + trailing_padding
	usedWidth := prefixLen + 1 + len(name) + 1 + 1 + priceLen
	dotCount := totalWidth - usedWidth
	if dotCount < 2 {
		// Not enough room for dots — fall back to simple space separation
		sp := " "
		if isCursor {
			sp = bgPlain.Render(" ")
		}
		return prefix + sp + bgPlain.Render(name) + sp + price
	}

	dots := bgIf(dotStyle, isCursor).Render(strings.Repeat(".", dotCount))
	sp := " "
	if isCursor {
		sp = bgPlain.Render(" ")
	}
	line := prefix + sp + bgPlain.Render(name) + sp + dots + sp + price

	// Pad with trailing spaces so background highlight covers the full row width
	visibleWidth := prefixLen + 1 + len(name) + 1 + dotCount + 1 + priceLen
	if visibleWidth < totalWidth {
		line += bgPlain.Render(strings.Repeat(" ", totalWidth-visibleWidth))
	}
	return line
}

func (m Model) renderMainLine(item listItem, isCursor bool, totals models.PriceResult) string {
	cursor := "  "
	if isCursor {
		cursor = bgIf(cursorStyle, true).Render("> ")
	} else {
		cursor = "  "
	}

	switch item.Type {
	case itemTypeGemHeader:
		sub := pricer.FormatPrice(totals.GemTotal, m.divinePrice)
		return groupHeaderStyle.Render(fmt.Sprintf(
			"── Gems (%d) ─── Subtotal: %s", len(m.gems), sub))

	case itemTypeGem:
		g := m.gems[item.GemIdx]
		cb := bgIf(checkboxOffStyle, isCursor).Render("[ ]")
		if g.Included {
			cb = bgIf(checkboxOnStyle, isCursor).Render("[x]")
		}
		name := fmt.Sprintf("%s (%d/%d)", g.Name, g.Level, g.Quality)
		priceText := "N/A"
		if g.Priced {
			priceText = pricer.FormatPrice(g.Price, m.divinePrice)
		} else if g.PriceError != "" {
			priceText = g.PriceError
		}
		price := bgIf(lipgloss.NewStyle(), isCursor).Render(priceText)
		if g.Priced {
			price = bgIf(priceStyle, isCursor).Render(priceText)
		} else if g.PriceError != "" {
			price = bgIf(errorStyle, isCursor).Render(priceText)
		}
		// cursor "  " or "> " = 2 visible chars, checkbox "[x]" = 3
		return dotLeaderLine(cursor+cb, 5, name, price, len(priceText), m.width, isCursor)

	case itemTypeUniqueHeader:
		sub := pricer.FormatPrice(totals.UniqueTotal, m.divinePrice)
		return groupHeaderStyle.Render(fmt.Sprintf(
			"── Uniques (%d) ─── Subtotal: %s", len(m.uniques), sub))

	case itemTypeUnique:
		u := m.uniques[item.ItemIdx]
		cb := bgIf(checkboxOffStyle, isCursor).Render("[ ]")
		if u.Included {
			cb = bgIf(checkboxOnStyle, isCursor).Render("[x]")
		}
		name := fmt.Sprintf("%s (%s)", u.Name, u.Slot)
		priceText := "N/A"
		if u.Priced {
			priceText = pricer.FormatPrice(u.PriceMin, m.divinePrice)
		} else if u.PriceError != "" {
			priceText = u.PriceError
		}
		price := bgIf(lipgloss.NewStyle(), isCursor).Render(priceText)
		if u.Priced {
			price = bgIf(priceStyle, isCursor).Render(priceText)
		} else if u.PriceError != "" {
			price = bgIf(errorStyle, isCursor).Render(priceText)
		}
		return dotLeaderLine(cursor+cb, 5, name, price, len(priceText), m.width, isCursor)

	case itemTypeRareHeader:
		sub := pricer.FormatPriceRange(totals.RareMinTotal, totals.RareMaxTotal, m.divinePrice)
		return groupHeaderStyle.Render(fmt.Sprintf(
			"── Rares (%d) ─── Subtotal: %s", len(m.rares), sub))

	case itemTypeRare:
		r := m.rares[item.ItemIdx]
		cb := bgIf(checkboxOffStyle, isCursor).Render("[ ]")
		if r.Included {
			cb = bgIf(checkboxOnStyle, isCursor).Render("[x]")
		}
		name := fmt.Sprintf("%s (%s)", r.BaseType, r.Slot)
		priceText := "N/A"
		if r.Priced {
			priceText = pricer.FormatPriceRange(r.PriceMin, r.PriceMax, m.divinePrice)
		} else if r.PriceError != "" {
			priceText = r.PriceError
		}
		price := bgIf(lipgloss.NewStyle(), isCursor).Render(priceText)
		if r.Priced {
			price = bgIf(priceStyle, isCursor).Render(priceText)
		} else if r.PriceError != "" {
			price = bgIf(errorStyle, isCursor).Render(priceText)
		}
		return dotLeaderLine(cursor+cb, 5, name, price, len(priceText), m.width, isCursor)
	}

	return ""
}

// -- Pricing command --

// decodePoBCmd returns a tea.Cmd that decodes the PoB export and extracts
// item/skill set metadata. The result arrives as a PoBDecodedMsg.
func decodePoBCmd(pobCode string) tea.Cmd {
	return func() tea.Msg {
		xmlData, err := pob.Decode(pobCode)
		if err != nil {
			return PoBDecodedMsg{Err: fmt.Errorf("failed to decode PoB: %w", err)}
		}
		itemSets, activeItem, err := pob.ExtractItemSets(xmlData)
		if err != nil {
			return PoBDecodedMsg{Err: fmt.Errorf("failed to extract item sets: %w", err)}
		}
		skillSets, activeSkill, err := pob.ExtractSkillSets(xmlData)
		if err != nil {
			return PoBDecodedMsg{Err: fmt.Errorf("failed to extract skill sets: %w", err)}
		}
		return PoBDecodedMsg{
			XML:            xmlData,
			ItemSets:       itemSets,
			SkillSets:      skillSets,
			ActiveItemSet:  activeItem,
			ActiveSkillSet: activeSkill,
		}
	}
}

// startPricingFromXMLCmd returns a tea.Cmd that runs the full pricing pipeline
// using the already-decoded XML and the selected item/skill set IDs stored on
// the model. This is the primary path after the loadout picker.
func (m Model) startPricingFromXMLCmd() tea.Cmd {
	config := m.config
	xmlData := m.decodedXML
	itemSetID := m.activeItemSetID
	skillSetID := m.activeSkillSetID
	return func() tea.Msg {
		// Parse items and gems with the selected set IDs
		items, err := pob.ParseItems(xmlData, itemSetID)
		if err != nil {
			return PricingDoneMsg{Err: fmt.Errorf("failed to parse items: %w", err)}
		}

		gems, err := pob.ParseGems(xmlData, skillSetID)
		if err != nil {
			return PricingDoneMsg{Err: fmt.Errorf("failed to parse gems: %w", err)}
		}

		// Filter and classify
		gems = pricer.FilterGems(gems)
		uniques, rares := pricer.ClassifyItems(items)

		// Detect league
		league := config.League
		if league == "" {
			tc := pricer.New("") // temp pricer for league detection
			detected, err := tc.TradeClient.DetectChallengeLeague()
			if err != nil {
				return PricingDoneMsg{Err: fmt.Errorf("failed to detect league: %w", err)}
			}
			league = detected
		}

		// Initialize pricer
		p := pricer.New(league)
		p.MinValueMult = float64(config.MinValue) / 100.0

		// Set up cache
		if !config.NoCache && config.CacheTTL > 0 {
			ttl := time.Duration(config.CacheTTL) * time.Minute
			dc, err := cache.New("", ttl)
			if err == nil {
				p.TradeClient.SetCache(dc)
			}
		}

		// Init (fetch ninja data + trade stats)
		err = p.Init(func(msg string) {})
		if err != nil {
			return PricingDoneMsg{Err: fmt.Errorf("failed to initialize pricer: %w", err)}
		}

		// Price all items
		pricedGems := p.PriceGems(gems)
		pricedUniques := p.PriceUniques(uniques)
		pricedRares := p.PriceRares(rares, func(msg string) {})

		return PricingDoneMsg{
			Gems:        pricedGems,
			Uniques:     pricedUniques,
			Rares:       pricedRares,
			DivinePrice: p.DivinePrice,
			League:      league,
			Pricer:      p,
		}
	}
}

// startPricingCmd returns a tea.Cmd that decodes and prices a build from its
// PoB code. Used when re-pricing a saved build (set IDs are taken from the model).
func (m Model) startPricingCmd(pobCode string) tea.Cmd {
	config := m.config
	itemSetID := m.activeItemSetID
	skillSetID := m.activeSkillSetID
	return func() tea.Msg {
		// Decode PoB
		xmlData, err := pob.Decode(pobCode)
		if err != nil {
			return PricingDoneMsg{Err: fmt.Errorf("failed to decode PoB: %w", err)}
		}

		// Parse items and gems with the selected set IDs
		items, err := pob.ParseItems(xmlData, itemSetID)
		if err != nil {
			return PricingDoneMsg{Err: fmt.Errorf("failed to parse items: %w", err)}
		}

		gems, err := pob.ParseGems(xmlData, skillSetID)
		if err != nil {
			return PricingDoneMsg{Err: fmt.Errorf("failed to parse gems: %w", err)}
		}

		// Filter and classify
		gems = pricer.FilterGems(gems)
		uniques, rares := pricer.ClassifyItems(items)

		// Detect league
		league := config.League
		if league == "" {
			tc := pricer.New("") // temp pricer for league detection
			detected, err := tc.TradeClient.DetectChallengeLeague()
			if err != nil {
				return PricingDoneMsg{Err: fmt.Errorf("failed to detect league: %w", err)}
			}
			league = detected
		}

		// Initialize pricer
		p := pricer.New(league)
		p.MinValueMult = float64(config.MinValue) / 100.0

		// Set up cache
		if !config.NoCache && config.CacheTTL > 0 {
			ttl := time.Duration(config.CacheTTL) * time.Minute
			dc, err := cache.New("", ttl)
			if err == nil {
				p.TradeClient.SetCache(dc)
			}
		}

		// Init (fetch ninja data + trade stats)
		err = p.Init(func(msg string) {
			// Can't send tea.Msg from inside a Cmd closure easily,
			// so progress is not reported for now. The loading view
			// shows a generic "pricing..." message.
		})
		if err != nil {
			return PricingDoneMsg{Err: fmt.Errorf("failed to initialize pricer: %w", err)}
		}

		// Price all items
		pricedGems := p.PriceGems(gems)
		pricedUniques := p.PriceUniques(uniques)
		pricedRares := p.PriceRares(rares, func(msg string) {})

		return PricingDoneMsg{
			Gems:        pricedGems,
			Uniques:     pricedUniques,
			Rares:       pricedRares,
			DivinePrice: p.DivinePrice,
			League:      league,
			Pricer:      p,
		}
	}
}

// refreshPricingCmd returns a tea.Cmd that re-prices all items using the current
// configuration (mod toggles, search levels, base type settings, etc.) without
// re-parsing the PoB code. It re-initializes the pricer to get fresh ninja data
// (updated divine price, unique prices, gem prices).
func (m Model) refreshPricingCmd() tea.Cmd {
	config := m.config
	league := m.league
	// Copy current item state so the closure is safe to run async
	gems := make([]models.Gem, len(m.gems))
	copy(gems, m.gems)
	uniques := make([]models.Item, len(m.uniques))
	copy(uniques, m.uniques)
	rares := make([]models.Item, len(m.rares))
	copy(rares, m.rares)

	return func() tea.Msg {
		// Create a fresh pricer to get updated ninja data
		p := pricer.New(league)
		p.MinValueMult = float64(config.MinValue) / 100.0

		// Set up cache
		if !config.NoCache && config.CacheTTL > 0 {
			ttl := time.Duration(config.CacheTTL) * time.Minute
			dc, err := cache.New("", ttl)
			if err == nil {
				p.TradeClient.SetCache(dc)
			}
		}

		// Init (fetch fresh ninja data + trade stats)
		err := p.Init(func(msg string) {})
		if err != nil {
			return RefreshDoneMsg{Err: fmt.Errorf("failed to initialize pricer: %w", err)}
		}

		// Re-price all items using current configuration
		pricedGems := p.PriceGems(gems)
		pricedUniques := p.PriceUniques(uniques)
		pricedRares := p.PriceRares(rares, func(msg string) {})

		return RefreshDoneMsg{
			Gems:        pricedGems,
			Uniques:     pricedUniques,
			Rares:       pricedRares,
			DivinePrice: p.DivinePrice,
		}
	}
}

// initPricerCmd returns a tea.Cmd that initializes a pricer in the background.
// Used when loading a build from cache so the pricer is ready for re-searches.
func initPricerCmd(config Config, league string) tea.Cmd {
	return func() tea.Msg {
		p := pricer.New(league)
		p.MinValueMult = float64(config.MinValue) / 100.0

		// Set up disk cache
		if !config.NoCache && config.CacheTTL > 0 {
			ttl := time.Duration(config.CacheTTL) * time.Minute
			dc, err := cache.New("", ttl)
			if err == nil {
				p.TradeClient.SetCache(dc)
			}
		}

		// Init (fetch ninja data + trade stats in parallel)
		err := p.Init(func(msg string) {})
		if err != nil {
			return PricerReadyMsg{Pricer: p, Err: err}
		}
		return PricerReadyMsg{Pricer: p}
	}
}

// -- Helpers --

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
