package trade

import (
	"testing"
)

func TestStatMatcher(t *testing.T) {
	// Simulate some trade API stat entries
	stats := []StatEntry{
		{ID: "explicit.stat_3299347043", Text: "+#% to Fire Resistance", Type: "explicit"},
		{ID: "explicit.stat_1671376347", Text: "+#% to Cold Resistance", Type: "explicit"},
		{ID: "explicit.stat_4220027924", Text: "+#% to Lightning Resistance", Type: "explicit"},
		{ID: "explicit.stat_3325883026", Text: "+# to maximum Life", Type: "explicit"},
		{ID: "pseudo.pseudo_total_life", Text: "+# total maximum Life", Type: "pseudo"},
		{ID: "implicit.stat_3299347043", Text: "+#% to Fire Resistance", Type: "implicit"},
		{ID: "crafted.stat_3325883026", Text: "+# to maximum Life", Type: "crafted"},
		{ID: "explicit.stat_2923486259", Text: "Adds # to # Physical Damage to Attacks", Type: "explicit"},
		{ID: "explicit.stat_1940865751", Text: "#% increased Attack Speed", Type: "explicit"},
		{ID: "explicit.stat_684007587", Text: "+# to Strength", Type: "explicit"},
	}

	matcher := NewStatMatcher(stats)

	// Test exact match
	id, found := matcher.MatchMod("+42% to Fire Resistance", "explicit")
	if !found {
		t.Error("Expected to find fire resistance stat")
	}
	if id != "explicit.stat_3299347043" {
		t.Errorf("Expected explicit fire res ID, got %s", id)
	}

	// Test implicit match
	id, found = matcher.MatchMod("+15% to Fire Resistance", "implicit")
	if !found {
		t.Error("Expected to find implicit fire resistance stat")
	}
	if id != "implicit.stat_3299347043" {
		t.Errorf("Expected implicit fire res ID, got %s", id)
	}

	// Test crafted match
	id, found = matcher.MatchMod("+60 to maximum Life", "crafted")
	if !found {
		t.Error("Expected to find crafted life stat")
	}
	if id != "crafted.stat_3325883026" {
		t.Errorf("Expected crafted life ID, got %s", id)
	}

	// Test range mod (two values)
	id, found = matcher.MatchMod("Adds 5 to 11 Physical Damage to Attacks", "explicit")
	if !found {
		t.Error("Expected to find phys damage stat")
	}
	if id != "explicit.stat_2923486259" {
		t.Errorf("Expected phys damage ID, got %s", id)
	}

	// Test percentage mod
	id, found = matcher.MatchMod("15% increased Attack Speed", "explicit")
	if !found {
		t.Error("Expected to find attack speed stat")
	}
	if id != "explicit.stat_1940865751" {
		t.Errorf("Expected attack speed ID, got %s", id)
	}

	// Test no match
	_, found = matcher.MatchMod("Some completely unknown mod", "explicit")
	if found {
		t.Error("Expected no match for unknown mod")
	}
}

func TestNormalizeStatText(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"+#% to Fire Resistance", "#% to fire resistance"},
		{"  +# to maximum Life  ", "# to maximum life"},
		{"Adds # to # Physical Damage", "adds # to # physical damage"},
	}

	for _, tt := range tests {
		result := normalizeStatText(tt.input)
		if result != tt.expected {
			t.Errorf("normalizeStatText(%q) = %q, want %q", tt.input, result, tt.expected)
		}
	}
}

func TestParseRateLimitHeader(t *testing.T) {
	rules, err := parseRateLimitHeader("12:4:60,16:12:300")
	if err != nil {
		t.Fatalf("parseRateLimitHeader failed: %v", err)
	}

	if len(rules) != 2 {
		t.Fatalf("Expected 2 rules, got %d", len(rules))
	}

	if rules[0].maxHits != 12 {
		t.Errorf("Rule 0 maxHits: expected 12, got %d", rules[0].maxHits)
	}
	if rules[0].period.Seconds() != 4 {
		t.Errorf("Rule 0 period: expected 4s, got %v", rules[0].period)
	}
	if rules[0].penalty.Seconds() != 60 {
		t.Errorf("Rule 0 penalty: expected 60s, got %v", rules[0].penalty)
	}

	if rules[1].maxHits != 16 {
		t.Errorf("Rule 1 maxHits: expected 16, got %d", rules[1].maxHits)
	}
}
