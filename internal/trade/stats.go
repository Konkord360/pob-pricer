package trade

import (
	"regexp"
	"strings"
	"unicode"
)

// StatEntry represents a single stat/mod from the trade API's stat data.
type StatEntry struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	Type string `json:"type"` // "explicit", "implicit", "pseudo", "crafted", "fractured", etc.
}

// StatMatcher holds the parsed stat data and provides mod text -> stat ID matching.
type StatMatcher struct {
	stats      []StatEntry
	normalized map[string][]StatEntry // normalized text -> entries
}

// NewStatMatcher creates a matcher from raw stat entries.
func NewStatMatcher(stats []StatEntry) *StatMatcher {
	sm := &StatMatcher{
		stats:      stats,
		normalized: make(map[string][]StatEntry),
	}

	for _, s := range stats {
		norm := normalizeStatText(s.Text)
		sm.normalized[norm] = append(sm.normalized[norm], s)
	}

	return sm
}

// hashPlaceholder matches the # placeholder in trade stat text.
var hashPlaceholder = regexp.MustCompile(`#`)

// numbersInText matches numbers (including decimals and negatives) in mod text.
var numbersInText = regexp.MustCompile(`[+-]?\d+\.?\d*`)

// MatchMod attempts to find the trade stat ID for a given PoB mod text.
// It returns the stat ID, the mod type prefix, and whether a match was found.
func (sm *StatMatcher) MatchMod(modText string, modType string) (string, bool) {
	// Normalize the mod text: replace numbers with #
	normalized := numbersInText.ReplaceAllString(modText, "#")
	normalized = normalizeStatText(normalized)

	// Determine which stat type prefixes to search
	prefixes := modTypeToPrefixes(modType)

	// Try exact match first
	if entries, ok := sm.normalized[normalized]; ok {
		for _, entry := range entries {
			for _, prefix := range prefixes {
				if strings.HasPrefix(entry.ID, prefix+".") || prefix == "" {
					return entry.ID, true
				}
			}
		}
		// If no type-specific match, return any match
		if len(entries) > 0 {
			return entries[0].ID, true
		}
	}

	// Try fuzzy match: strip common prefixes/suffixes and re-match
	fuzzyNorm := fuzzyNormalize(normalized)
	for normText, entries := range sm.normalized {
		if fuzzyNormalize(normText) == fuzzyNorm {
			for _, entry := range entries {
				for _, prefix := range prefixes {
					if strings.HasPrefix(entry.ID, prefix+".") || prefix == "" {
						return entry.ID, true
					}
				}
			}
			if len(entries) > 0 {
				return entries[0].ID, true
			}
		}
	}

	return "", false
}

// normalizeStatText normalizes a stat text for comparison.
// Lowercases, strips extra spaces, replaces # placeholders uniformly.
func normalizeStatText(text string) string {
	text = strings.ToLower(text)
	text = strings.TrimSpace(text)
	// Collapse multiple spaces
	text = regexp.MustCompile(`\s+`).ReplaceAllString(text, " ")
	// Normalize # with optional + prefix
	text = regexp.MustCompile(`[+-]?#`).ReplaceAllString(text, "#")
	return text
}

// fuzzyNormalize does more aggressive normalization for fuzzy matching.
func fuzzyNormalize(text string) string {
	text = normalizeStatText(text)
	// Remove common words that might differ
	text = strings.ReplaceAll(text, "increased", "")
	text = strings.ReplaceAll(text, "reduced", "")
	text = strings.ReplaceAll(text, "more", "")
	text = strings.ReplaceAll(text, "less", "")
	// Remove all non-alphanumeric except #
	var result strings.Builder
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '#' {
			result.WriteRune(r)
		}
	}
	return result.String()
}

// modTypeToPrefixes maps PoB mod types to trade API stat ID prefixes.
func modTypeToPrefixes(modType string) []string {
	switch strings.ToLower(modType) {
	case "implicit":
		return []string{"implicit"}
	case "explicit":
		return []string{"explicit"}
	case "crafted":
		return []string{"crafted"}
	case "fractured":
		return []string{"fractured"}
	case "enchant":
		return []string{"enchant"}
	case "synthesis":
		return []string{"implicit"} // Synthesis mods appear as implicits in trade
	default:
		return []string{"explicit", "implicit", "crafted", "fractured", "pseudo"}
	}
}
