package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/konrad/pob-pricer/internal/builds"
	"github.com/konrad/pob-pricer/internal/pricer"
)

// -- Build picker update --

func (m Model) updateBuildPicker(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit

	case "q":
		// Only quit if the text input is empty (so user can type 'q')
		if m.pobInput.Value() == "" {
			return m, tea.Quit
		}
		// Otherwise pass through to text input
		var cmd tea.Cmd
		m.pobInput, cmd = m.pobInput.Update(msg)
		return m, cmd

	case "enter":
		val := strings.TrimSpace(m.pobInput.Value())
		if val != "" {
			// User pasted a PoB code — go to name input
			m.pendingPoB = val
			m.pobInput.SetValue("")
			m.view = viewBuildName
			m.nameInput.SetValue("")
			m.nameInput.Focus()
			return m, m.nameInput.Focus()
		}
		// Enter on build list — load selected build
		if len(m.savedBuilds) > 0 && m.buildCursor >= 0 && m.buildCursor < len(m.savedBuilds) {
			sb := m.savedBuilds[m.buildCursor]
			if sb.CachedResult != nil {
				// Load from cache
				m.gems = sb.CachedResult.Gems
				m.uniques = sb.CachedResult.Uniques
				m.rares = sb.CachedResult.Rares
				m.divinePrice = sb.CachedResult.DivinePrice
				m.league = sb.CachedResult.League
				m.currentBuildName = sb.Name
				m.pendingPoB = sb.PoBCode
				m.activeItemSetID = sb.ActiveItemSetID
				m.activeSkillSetID = sb.ActiveSkillSetID
				m.pricerRef = pricer.New(m.league) // minimal pricer for editors (view only)
				m.buildFlatList()
				m.cursor = 0
				m.scrollTop = 0
				m.view = viewMain
				m.statusMsg = fmt.Sprintf("Loaded cached prices from %s", sb.CachedResult.PricedAt.Format("Jan 2 15:04"))
				// Kick off background pricer init so re-search works
				return m, initPricerCmd(m.config, m.league)
			}
			// No cache — re-price
			m.pendingPoB = sb.PoBCode
			m.currentBuildName = sb.Name
			m.activeItemSetID = sb.ActiveItemSetID
			m.activeSkillSetID = sb.ActiveSkillSetID
			m.loadingMsgs = []string{"Starting pricing..."}
			m.view = viewLoading
			return m, m.startPricingCmd(sb.PoBCode)
		}
		return m, nil

	case "up", "k":
		if m.buildCursor > 0 {
			m.buildCursor--
		}
		return m, nil

	case "down", "j":
		if m.buildCursor < len(m.savedBuilds)-1 {
			m.buildCursor++
		}
		return m, nil

	case "r":
		// Re-price selected build
		if m.pobInput.Value() == "" && len(m.savedBuilds) > 0 && m.buildCursor >= 0 && m.buildCursor < len(m.savedBuilds) {
			sb := m.savedBuilds[m.buildCursor]
			m.pendingPoB = sb.PoBCode
			m.currentBuildName = sb.Name
			m.activeItemSetID = sb.ActiveItemSetID
			m.activeSkillSetID = sb.ActiveSkillSetID
			m.loadingMsgs = []string{"Re-pricing build..."}
			m.view = viewLoading
			return m, m.startPricingCmd(sb.PoBCode)
		}
		// Otherwise pass through to text input
		var cmd tea.Cmd
		m.pobInput, cmd = m.pobInput.Update(msg)
		return m, cmd

	case "d":
		// Delete selected build
		if m.pobInput.Value() == "" && len(m.savedBuilds) > 0 && m.buildCursor >= 0 && m.buildCursor < len(m.savedBuilds) {
			name := m.savedBuilds[m.buildCursor].Name
			_ = builds.DeleteBuild(name)
			// Remove from list
			m.savedBuilds = append(m.savedBuilds[:m.buildCursor], m.savedBuilds[m.buildCursor+1:]...)
			if m.buildCursor >= len(m.savedBuilds) && m.buildCursor > 0 {
				m.buildCursor--
			}
			m.statusMsg = fmt.Sprintf("Deleted build: %s", name)
			return m, nil
		}
		// Otherwise pass through to text input
		var cmd tea.Cmd
		m.pobInput, cmd = m.pobInput.Update(msg)
		return m, cmd

	default:
		// Pass all other keys to the text input
		var cmd tea.Cmd
		m.pobInput, cmd = m.pobInput.Update(msg)
		return m, cmd
	}
}

// -- Build name input update --

func (m Model) updateBuildName(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit

	case "esc":
		// Cancel — back to build picker
		m.view = viewBuildPicker
		m.pendingPoB = ""
		m.pobInput.Focus()
		return m, m.pobInput.Focus()

	case "enter":
		name := strings.TrimSpace(m.nameInput.Value())
		if name == "" {
			// Default name with timestamp
			name = fmt.Sprintf("Build %s", time.Now().Format("Jan 2 15:04"))
		}
		m.currentBuildName = name
		m.loadingMsgs = []string{"Decoding PoB export..."}
		m.view = viewLoading
		return m, decodePoBCmd(m.pendingPoB)

	default:
		var cmd tea.Cmd
		m.nameInput, cmd = m.nameInput.Update(msg)
		return m, cmd
	}
}

// -- Loading view update --

func (m Model) updateLoading(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	}
	return m, nil
}

// -- Build picker view --

func (m Model) viewBuildPickerView() string {
	var b strings.Builder

	title := titleStyle.Render(" PoB Build Pricer ")
	b.WriteString(title)
	b.WriteString("\n\n")

	// PoB code input
	b.WriteString("  Paste PoB export code:\n")
	b.WriteString(fmt.Sprintf("  %s\n", m.pobInput.View()))
	b.WriteString("\n")

	// Saved builds
	if len(m.savedBuilds) > 0 {
		b.WriteString(fmt.Sprintf("  %s\n\n", groupHeaderStyle.Render("── Saved Builds ──")))

		for i, sb := range m.savedBuilds {
			cursor := "  "
			if i == m.buildCursor {
				cursor = cursorStyle.Render("> ")
			}

			name := buildPickerStyle.Render(sb.Name)

			// Show cached pricing info
			info := dimStyle.Render("(not yet priced)")
			if sb.CachedResult != nil {
				age := time.Since(sb.CachedResult.PricedAt)
				ageStr := formatAge(age)
				total := pricer.CalculateTotals(
					sb.CachedResult.Gems,
					sb.CachedResult.Uniques,
					sb.CachedResult.Rares,
				)
				priceStr := pricer.FormatPrice(total.GrandTotal, sb.CachedResult.DivinePrice)
				info = dimStyle.Render(fmt.Sprintf("%s  %s  (%s ago)", sb.CachedResult.League, priceStr, ageStr))
			}

			b.WriteString(fmt.Sprintf("  %s%s  %s\n", cursor, name, info))
		}
	} else {
		b.WriteString(dimStyle.Render("  No saved builds. Paste a PoB code above to get started."))
		b.WriteString("\n")
	}

	// Status
	if m.statusMsg != "" {
		b.WriteString(fmt.Sprintf("\n  %s\n", m.statusMsg))
	}

	// Help
	b.WriteString("\n")
	help := "[enter] submit/load"
	if len(m.savedBuilds) > 0 {
		help += "  [r] re-price  [d] delete"
	}
	help += "  [q] quit"
	b.WriteString(helpStyle.Render("  " + help))
	b.WriteString("\n")

	return b.String()
}

// -- Build name input view --

func (m Model) viewBuildNameView() string {
	var b strings.Builder

	title := titleStyle.Render(" Name Your Build ")
	b.WriteString(title)
	b.WriteString("\n\n")

	b.WriteString("  Enter a name for this build:\n")
	b.WriteString(fmt.Sprintf("  %s\n", m.nameInput.View()))
	b.WriteString("\n")
	b.WriteString(dimStyle.Render("  Press enter to confirm (leave blank for auto-name), esc to cancel."))
	b.WriteString("\n")

	return b.String()
}

// -- Loading view --

func (m Model) viewLoadingView() string {
	var b strings.Builder

	title := titleStyle.Render(fmt.Sprintf(" Pricing: %s ", m.currentBuildName))
	b.WriteString(title)
	b.WriteString("\n\n")

	for _, msg := range m.loadingMsgs {
		b.WriteString(fmt.Sprintf("  %s\n", loadingStyle.Render(msg)))
	}

	b.WriteString("\n")
	b.WriteString(dimStyle.Render("  Please wait... this may take a moment for rare items."))
	b.WriteString("\n")

	return b.String()
}

// -- Loadout picker update --

func (m Model) updateLoadoutPicker(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit

	case "esc":
		// Cancel — back to build picker
		m.view = viewBuildPicker
		m.decodedXML = ""
		m.pobInput.Focus()
		return m, m.pobInput.Focus()

	case "up", "k":
		if m.loadoutCursor > 0 {
			m.loadoutCursor--
		}
		return m, nil

	case "down", "j":
		maxRow := 0
		if len(m.availSkillSets) > 0 {
			maxRow = 1
		}
		if m.loadoutCursor < maxRow {
			m.loadoutCursor++
		}
		return m, nil

	case "left", "h":
		if m.loadoutCursor == 0 && len(m.availItemSets) > 0 {
			m.loadoutItemIdx--
			if m.loadoutItemIdx < 0 {
				m.loadoutItemIdx = len(m.availItemSets) - 1
			}
			m.activeItemSetID = m.availItemSets[m.loadoutItemIdx].ID
		} else if m.loadoutCursor == 1 && len(m.availSkillSets) > 0 {
			m.loadoutSkillIdx--
			if m.loadoutSkillIdx < 0 {
				m.loadoutSkillIdx = len(m.availSkillSets) - 1
			}
			m.activeSkillSetID = m.availSkillSets[m.loadoutSkillIdx].ID
		}
		return m, nil

	case "right", "l":
		if m.loadoutCursor == 0 && len(m.availItemSets) > 0 {
			m.loadoutItemIdx++
			if m.loadoutItemIdx >= len(m.availItemSets) {
				m.loadoutItemIdx = 0
			}
			m.activeItemSetID = m.availItemSets[m.loadoutItemIdx].ID
		} else if m.loadoutCursor == 1 && len(m.availSkillSets) > 0 {
			m.loadoutSkillIdx++
			if m.loadoutSkillIdx >= len(m.availSkillSets) {
				m.loadoutSkillIdx = 0
			}
			m.activeSkillSetID = m.availSkillSets[m.loadoutSkillIdx].ID
		}
		return m, nil

	case "enter":
		// Confirm selection — proceed to pricing
		m.loadingMsgs = []string{"Starting pricing..."}
		m.view = viewLoading
		return m, m.startPricingFromXMLCmd()
	}
	return m, nil
}

// -- Loadout picker view --

func (m Model) viewLoadoutPickerView() string {
	var b strings.Builder

	title := titleStyle.Render(" Select Loadout ")
	b.WriteString(title)
	b.WriteString("\n\n")

	// Gear set row
	if len(m.availItemSets) > 0 {
		cursor := "  "
		if m.loadoutCursor == 0 {
			cursor = cursorStyle.Render("> ")
		}
		setName := m.availItemSets[m.loadoutItemIdx].Title
		label := fmt.Sprintf("Gear Set:  [< %s >]", setName)
		countInfo := dimStyle.Render(fmt.Sprintf("  (%d/%d)", m.loadoutItemIdx+1, len(m.availItemSets)))
		b.WriteString(fmt.Sprintf("  %s%s%s\n", cursor, buildPickerStyle.Render(label), countInfo))
	}

	// Skill set row
	if len(m.availSkillSets) > 0 {
		cursor := "  "
		if m.loadoutCursor == 1 {
			cursor = cursorStyle.Render("> ")
		}
		setName := m.availSkillSets[m.loadoutSkillIdx].Title
		label := fmt.Sprintf("Skill Set: [< %s >]", setName)
		countInfo := dimStyle.Render(fmt.Sprintf("  (%d/%d)", m.loadoutSkillIdx+1, len(m.availSkillSets)))
		b.WriteString(fmt.Sprintf("  %s%s%s\n", cursor, buildPickerStyle.Render(label), countInfo))
	}

	b.WriteString("\n")
	b.WriteString(dimStyle.Render("  Use left/right to cycle sets, enter to confirm, esc to cancel."))
	b.WriteString("\n")

	return b.String()
}

// -- League input update --

func (m Model) updateLeagueInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit

	case "esc":
		// Cancel — back to main view
		m.view = viewMain
		return m, nil

	case "enter":
		league := strings.TrimSpace(m.leagueInput.Value())
		if league == "" {
			m.statusMsg = "League name cannot be empty."
			return m, nil
		}
		m.league = league
		m.view = viewMain
		m.statusMsg = fmt.Sprintf("League set to %s. Pricer re-initializing... Press [r] to refresh prices.", league)
		// Re-initialize the pricer for the new league in the background
		return m, initPricerCmd(m.config, league)

	default:
		var cmd tea.Cmd
		m.leagueInput, cmd = m.leagueInput.Update(msg)
		return m, cmd
	}
}

// -- League input view --

func (m Model) viewLeagueInputView() string {
	var b strings.Builder

	title := titleStyle.Render(" Switch League ")
	b.WriteString(title)
	b.WriteString("\n\n")

	b.WriteString(fmt.Sprintf("  Current league: %s\n\n", buildPickerStyle.Render(m.league)))
	b.WriteString("  Enter new league name:\n")
	b.WriteString(fmt.Sprintf("  %s\n", m.leagueInput.View()))
	b.WriteString("\n")
	b.WriteString(dimStyle.Render("  Press enter to confirm, esc to cancel."))
	b.WriteString("\n")

	return b.String()
}

// -- Helpers --

func formatAge(d time.Duration) string {
	if d < time.Minute {
		return "just now"
	}
	if d < time.Hour {
		mins := int(d.Minutes())
		if mins == 1 {
			return "1 min"
		}
		return fmt.Sprintf("%d min", mins)
	}
	if d < 24*time.Hour {
		hours := int(d.Hours())
		if hours == 1 {
			return "1 hour"
		}
		return fmt.Sprintf("%d hours", hours)
	}
	days := int(d.Hours() / 24)
	if days == 1 {
		return "1 day"
	}
	return fmt.Sprintf("%d days", days)
}
