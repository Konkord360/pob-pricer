package pob

import (
	"encoding/xml"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/konrad/pob-pricer/internal/models"
)

// xmlPathOfBuilding is the top-level XML structure.
type xmlPathOfBuilding struct {
	XMLName xml.Name `xml:"PathOfBuilding"`
	Items   xmlItems `xml:"Items"`
}

type xmlItems struct {
	ActiveItemSet   int          `xml:"activeItemSet,attr"`
	UseSecondWeapon string       `xml:"useSecondWeaponSet,attr"`
	Items           []xmlItem    `xml:"Item"`
	ItemSets        []xmlItemSet `xml:"ItemSet"`
}

type xmlItem struct {
	ID      int    `xml:"id,attr"`
	Variant string `xml:"variant,attr"`
	Content string `xml:",chardata"`
}

type xmlItemSet struct {
	ID    int       `xml:"id,attr"`
	Title string    `xml:"title,attr"`
	Slots []xmlSlot `xml:"Slot"`
}

type xmlSlot struct {
	Name   string `xml:"name,attr"`
	ItemID int    `xml:"itemId,attr"`
	Active string `xml:"active,attr"`
}

// SetInfo describes an item set or skill set extracted from a PoB export.
type SetInfo struct {
	ID    int
	Title string
}

// ExtractItemSets parses the XML and returns the available item sets together
// with the active item set ID stored in the build.
func ExtractItemSets(xmlData string) ([]SetInfo, int, error) {
	var p xmlPathOfBuilding
	if err := xml.Unmarshal([]byte(xmlData), &p); err != nil {
		return nil, 0, fmt.Errorf("xml unmarshal failed: %w", err)
	}
	var sets []SetInfo
	for _, is := range p.Items.ItemSets {
		title := is.Title
		if title == "" {
			title = fmt.Sprintf("Set %d", is.ID)
		}
		sets = append(sets, SetInfo{ID: is.ID, Title: title})
	}
	return sets, p.Items.ActiveItemSet, nil
}

// pobTagRegex matches PoB-specific inline tags like {variant:1,2}, {crafted}, {fractured}, etc.
var pobTagRegex = regexp.MustCompile(`\{[^}]+\}`)

// numberRegex extracts numbers (including decimals and negatives) from mod text.
var numberRegex = regexp.MustCompile(`[-+]?\d+\.?\d*`)

// ParseItems parses the <Items> section from PoB XML and returns a slice of Item models.
// itemSetID selects which item set to use for slot mapping. If 0, the build's
// activeItemSet is used. If that is also 0, the first item set is used.
func ParseItems(xmlData string, itemSetID int) ([]models.Item, error) {
	var pob xmlPathOfBuilding
	if err := xml.Unmarshal([]byte(xmlData), &pob); err != nil {
		return nil, fmt.Errorf("xml unmarshal failed: %w", err)
	}

	// Resolve which item set to use
	targetID := itemSetID
	if targetID == 0 {
		targetID = pob.Items.ActiveItemSet
	}

	// Build slot map from the selected item set only
	slotMap := make(map[int]string)
	found := false
	for _, itemSet := range pob.Items.ItemSets {
		if targetID > 0 && itemSet.ID != targetID {
			continue
		}
		// Use this set (first match or explicit match)
		for _, slot := range itemSet.Slots {
			if slot.ItemID > 0 {
				slotMap[slot.ItemID] = slot.Name
			}
		}
		found = true
		break
	}

	// Fallback: if no matching set found, use all sets (legacy behavior)
	if !found {
		for _, itemSet := range pob.Items.ItemSets {
			for _, slot := range itemSet.Slots {
				if slot.ItemID > 0 {
					slotMap[slot.ItemID] = slot.Name
				}
			}
		}
	}

	var items []models.Item
	for _, xmlItem := range pob.Items.Items {
		item, err := parseItemText(xmlItem.Content, xmlItem.ID)
		if err != nil {
			// Skip items we can't parse, but log them
			continue
		}
		item.Variant = xmlItem.Variant
		if slot, ok := slotMap[xmlItem.ID]; ok {
			item.Slot = slot
		}
		item.Included = true         // Include by default
		item.BaseTypeEnabled = false // Base type excluded from trade search by default
		items = append(items, item)
	}

	return items, nil
}

// parseItemText parses the raw text block of a PoB item.
func parseItemText(raw string, id int) (models.Item, error) {
	item := models.Item{ID: id}

	lines := strings.Split(strings.TrimSpace(raw), "\n")
	if len(lines) < 2 {
		return item, fmt.Errorf("item %d: too few lines", id)
	}

	// Clean up lines
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}

	// Filter out empty lines at the start
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}

	// State machine for parsing
	type parseState int
	const (
		stateHeader parseState = iota
		stateProperties
		stateImplicits
		stateExplicits
	)
	state := stateHeader

	var implicitCount int
	lineIdx := 0

	for lineIdx < len(lines) {
		line := lines[lineIdx]
		lineIdx++

		// Skip PoB metadata lines we don't need for pricing
		if strings.HasPrefix(line, "Crafted: ") ||
			strings.HasPrefix(line, "Prefix: ") ||
			strings.HasPrefix(line, "Suffix: ") ||
			strings.HasPrefix(line, "League: ") ||
			strings.HasPrefix(line, "Unique ID: ") ||
			strings.HasPrefix(line, "Item Class: ") ||
			strings.HasPrefix(line, "Selected Variant: ") ||
			strings.HasPrefix(line, "Variant: ") ||
			strings.HasPrefix(line, "Has Alt Variant: ") ||
			strings.HasPrefix(line, "Has Alt Variant Two: ") ||
			strings.HasPrefix(line, "Has Alt Variant Three: ") ||
			strings.HasPrefix(line, "Has Alt Variant Four: ") ||
			strings.HasPrefix(line, "Has Alt Variant Five: ") ||
			strings.HasPrefix(line, "Catalyst: ") ||
			strings.HasPrefix(line, "CatalystQuality: ") ||
			strings.HasPrefix(line, "Eater Implicit: ") ||
			strings.HasPrefix(line, "Exarch Implicit: ") {
			continue
		}

		switch state {
		case stateHeader:
			if strings.HasPrefix(line, "Rarity: ") {
				rarity := strings.TrimPrefix(line, "Rarity: ")
				item.Rarity = models.Rarity(strings.TrimSpace(rarity))
				continue
			}

			// After rarity, read name and base type
			if item.Rarity != "" && item.Name == "" {
				if item.Rarity == models.RarityUnique || item.Rarity == models.RarityRare || item.Rarity == models.RarityRelic {
					// First line after rarity is the name
					item.Name = line
					// Next non-empty line is the base type
					for lineIdx < len(lines) {
						nextLine := strings.TrimSpace(lines[lineIdx])
						lineIdx++
						if nextLine != "" {
							item.BaseType = nextLine
							break
						}
					}
				} else {
					// Normal/Magic: the line IS the base type
					item.BaseType = line
					item.Name = line
				}
				state = stateProperties
				continue
			}

		case stateProperties:
			// Handle property lines
			if strings.HasPrefix(line, "Quality: ") {
				valStr := strings.TrimPrefix(line, "Quality: ")
				valStr = strings.Trim(valStr, "+%")
				if v, err := strconv.Atoi(valStr); err == nil {
					item.Quality = v
				}
				continue
			}
			if strings.HasPrefix(line, "Sockets: ") {
				item.Sockets = strings.TrimPrefix(line, "Sockets: ")
				continue
			}
			if strings.HasPrefix(line, "LevelReq: ") {
				valStr := strings.TrimPrefix(line, "LevelReq: ")
				if v, err := strconv.Atoi(valStr); err == nil {
					item.ItemLvl = v
				}
				continue
			}
			if line == "Corrupted" {
				item.Corrupted = true
				continue
			}
			if strings.HasPrefix(line, "Shaper Item") || strings.HasPrefix(line, "Elder Item") ||
				strings.HasPrefix(line, "Crusader Item") || strings.HasPrefix(line, "Hunter Item") ||
				strings.HasPrefix(line, "Redeemer Item") || strings.HasPrefix(line, "Warlord Item") {
				influence := strings.TrimSuffix(line, " Item")
				item.Influenced = append(item.Influenced, influence)
				continue
			}

			// PoB format: "Implicits: N" tells us how many implicit lines follow
			if strings.HasPrefix(line, "Implicits: ") {
				valStr := strings.TrimPrefix(line, "Implicits: ")
				if v, err := strconv.Atoi(strings.TrimSpace(valStr)); err == nil {
					implicitCount = v
				}
				state = stateImplicits
				continue
			}

			// Section separator
			if line == "--------" {
				continue
			}

		case stateImplicits:
			if implicitCount > 0 {
				mod := parseModLine(line, models.ModTypeImplicit)
				item.Mods = append(item.Mods, mod)
				implicitCount--
				if implicitCount == 0 {
					state = stateExplicits
				}
				continue
			}
			state = stateExplicits
			// Fall through to explicits
			fallthrough

		case stateExplicits:
			if line == "--------" || line == "" {
				continue
			}
			if line == "Corrupted" {
				item.Corrupted = true
				continue
			}
			modType := detectModType(line)
			mod := parseModLine(line, modType)
			item.Mods = append(item.Mods, mod)
		}
	}

	return item, nil
}

// detectModType checks for PoB inline tags to determine the mod type.
func detectModType(line string) models.ModType {
	lower := strings.ToLower(line)
	if strings.Contains(lower, "{crafted}") {
		return models.ModTypeCrafted
	}
	if strings.Contains(lower, "{fractured}") {
		return models.ModTypeFractured
	}
	if strings.Contains(lower, "{enchant}") {
		return models.ModTypeEnchant
	}
	if strings.Contains(lower, "{synthesis}") {
		return models.ModTypeSynthesis
	}
	if strings.Contains(lower, "{scourge}") {
		return models.ModTypeScourge
	}
	if strings.Contains(lower, "{crucible}") {
		return models.ModTypeCrucible
	}
	return models.ModTypeExplicit
}

// parseModLine parses a single mod line, stripping PoB tags and extracting numeric values.
func parseModLine(line string, modType models.ModType) models.Mod {
	// Strip PoB tags
	cleanText := pobTagRegex.ReplaceAllString(line, "")
	cleanText = strings.TrimSpace(cleanText)

	// Extract numeric values
	matches := numberRegex.FindAllString(cleanText, -1)
	var values []float64
	for _, m := range matches {
		if v, err := strconv.ParseFloat(m, 64); err == nil {
			values = append(values, v)
		}
	}

	return models.Mod{
		Text:    cleanText,
		Type:    modType,
		Values:  values,
		Enabled: true, // All mods enabled by default for search
	}
}
