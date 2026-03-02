package ninja

import "testing"

func TestFindGemPrice_ExactName(t *testing.T) {
	gems := []ItemLine{
		{Name: "Cyclone", GemLevel: 21, GemQuality: 20, ChaosValue: 50, DetailsID: "cyclone-21-20"},
		{Name: "Cyclone", GemLevel: 20, GemQuality: 20, ChaosValue: 10, DetailsID: "cyclone-20-20"},
	}

	price, detailsID, found := FindGemPrice(gems, "Cyclone", 21, 20)
	if !found {
		t.Fatal("expected to find Cyclone")
	}
	if price != 50 {
		t.Errorf("price = %v, want 50", price)
	}
	if detailsID != "cyclone-21-20" {
		t.Errorf("detailsID = %v, want cyclone-21-20", detailsID)
	}
}

func TestFindGemPrice_SupportSuffixFallback(t *testing.T) {
	// poe.ninja uses "Multistrike Support", PoB uses "Multistrike"
	gems := []ItemLine{
		{Name: "Multistrike Support", GemLevel: 21, GemQuality: 20, ChaosValue: 100, DetailsID: "multistrike-support-21-20"},
		{Name: "Multistrike Support", GemLevel: 20, GemQuality: 20, ChaosValue: 30, DetailsID: "multistrike-support-20-20"},
	}

	// Search with short PoB name
	price, detailsID, found := FindGemPrice(gems, "Multistrike", 21, 20)
	if !found {
		t.Fatal("expected to find Multistrike via Support suffix fallback")
	}
	if price != 100 {
		t.Errorf("price = %v, want 100", price)
	}
	if detailsID != "multistrike-support-21-20" {
		t.Errorf("detailsID = %v, want multistrike-support-21-20", detailsID)
	}
}

func TestFindGemPrice_AlreadyHasSupportSuffix(t *testing.T) {
	gems := []ItemLine{
		{Name: "Brutality Support", GemLevel: 20, GemQuality: 20, ChaosValue: 5, DetailsID: "brutality-support-20-20"},
	}

	// PoB already includes "Support" — should match directly, not double-append
	price, _, found := FindGemPrice(gems, "Brutality Support", 20, 20)
	if !found {
		t.Fatal("expected to find Brutality Support")
	}
	if price != 5 {
		t.Errorf("price = %v, want 5", price)
	}
}

func TestFindGemPrice_CaseInsensitive(t *testing.T) {
	gems := []ItemLine{
		{Name: "Melee Physical Damage Support", GemLevel: 20, GemQuality: 20, ChaosValue: 8, DetailsID: "mpd"},
	}

	price, _, found := FindGemPrice(gems, "melee physical damage", 20, 20)
	if !found {
		t.Fatal("expected case-insensitive match with Support fallback")
	}
	if price != 8 {
		t.Errorf("price = %v, want 8", price)
	}
}

func TestFindGemPrice_NotFound(t *testing.T) {
	gems := []ItemLine{
		{Name: "Cyclone", GemLevel: 20, GemQuality: 20, ChaosValue: 10},
	}

	_, _, found := FindGemPrice(gems, "Nonexistent Gem", 20, 20)
	if found {
		t.Fatal("expected not found")
	}
}

func TestFindGemPrice_LevelFallback(t *testing.T) {
	gems := []ItemLine{
		{Name: "Cyclone", GemLevel: 20, GemQuality: 20, ChaosValue: 10, DetailsID: "cyclone-20-20"},
		{Name: "Cyclone", GemLevel: 20, GemQuality: 0, ChaosValue: 3, DetailsID: "cyclone-20-0"},
	}

	// Search for level 20 quality 0 — should prefer exact match
	price, _, found := FindGemPrice(gems, "Cyclone", 20, 0)
	if !found {
		t.Fatal("expected to find Cyclone")
	}
	if price != 3 {
		t.Errorf("price = %v, want 3 (exact level+quality match)", price)
	}
}
