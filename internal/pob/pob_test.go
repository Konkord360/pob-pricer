package pob

import (
	"testing"
)

func TestDecodeAndParseItems(t *testing.T) {
	// This is a minimal test XML that simulates what the decoder would produce.
	// Testing the parser directly since we can't easily create a real PoB export in tests.
	xmlData := `<?xml version="1.0" encoding="UTF-8"?>
<PathOfBuilding>
	<Items activeItemSet="1" useSecondWeaponSet="false">
		<Item id="1">
Rarity: UNIQUE
Headhunter
Leather Belt
Implicits: 1
+40 to maximum Life
+55 to Strength
+55 to Dexterity
+40 to maximum Life
25% increased Damage with Hits against Rare monsters
When you Kill a Rare monster, you gain its Modifiers for 20 seconds
		</Item>
		<Item id="2">
Rarity: RARE
Havoc Veil
Vaal Regalia
Implicits: 0
+97 to maximum Life
+42% to Fire Resistance
+38% to Cold Resistance
{crafted}12% increased Stun and Block Recovery
		</Item>
		<Item id="3">
Rarity: NORMAL
Simple Robe
Implicits: 0
		</Item>
		<ItemSet id="1" useSecondWeaponSet="false">
			<Slot name="Belt" itemId="1"/>
			<Slot name="Body Armour" itemId="2"/>
		</ItemSet>
	</Items>
	<Skills>
		<SkillSet id="1">
			<Skill enabled="true" slot="Body Armour">
				<Gem nameSpec="Cyclone" level="21" quality="20" qualityId="Default" enabled="true"/>
				<Gem nameSpec="Brutality Support" level="20" quality="20" qualityId="Default" enabled="true"/>
			</Skill>
		</SkillSet>
	</Skills>
</PathOfBuilding>`

	// Test ParseItems (0 = use activeItemSet from XML)
	items, err := ParseItems(xmlData, 0)
	if err != nil {
		t.Fatalf("ParseItems failed: %v", err)
	}

	if len(items) != 3 {
		t.Fatalf("Expected 3 items, got %d", len(items))
	}

	// Check unique item
	hh := items[0]
	if hh.Rarity != "UNIQUE" {
		t.Errorf("Expected UNIQUE rarity, got %s", hh.Rarity)
	}
	if hh.Name != "Headhunter" {
		t.Errorf("Expected name 'Headhunter', got '%s'", hh.Name)
	}
	if hh.BaseType != "Leather Belt" {
		t.Errorf("Expected base type 'Leather Belt', got '%s'", hh.BaseType)
	}
	if hh.Slot != "Belt" {
		t.Errorf("Expected slot 'Belt', got '%s'", hh.Slot)
	}

	// Check rare item
	vr := items[1]
	if vr.Rarity != "RARE" {
		t.Errorf("Expected RARE rarity, got %s", vr.Rarity)
	}
	if vr.Name != "Havoc Veil" {
		t.Errorf("Expected name 'Havoc Veil', got '%s'", vr.Name)
	}
	if vr.BaseType != "Vaal Regalia" {
		t.Errorf("Expected base type 'Vaal Regalia', got '%s'", vr.BaseType)
	}
	if vr.Slot != "Body Armour" {
		t.Errorf("Expected slot 'Body Armour', got '%s'", vr.Slot)
	}

	// Check mods on the rare
	if len(vr.Mods) == 0 {
		t.Fatal("Expected mods on rare item")
	}

	// Find the crafted mod
	foundCrafted := false
	for _, mod := range vr.Mods {
		if mod.Type == "crafted" {
			foundCrafted = true
			break
		}
	}
	if !foundCrafted {
		t.Error("Expected a crafted mod on the rare item")
	}

	// Check that mods have values extracted
	foundLife := false
	for _, mod := range vr.Mods {
		if len(mod.Values) > 0 {
			for _, v := range mod.Values {
				if v == 97 {
					foundLife = true
					break
				}
			}
		}
	}
	if !foundLife {
		t.Error("Expected to find +97 life value in mods")
	}

	// Check unequipped item has no slot
	simple := items[2]
	if simple.Slot != "" {
		t.Errorf("Expected no slot for unequipped item, got '%s'", simple.Slot)
	}

	// Test ParseGems (0 = use activeSkillSet from XML)
	gems, err := ParseGems(xmlData, 0)
	if err != nil {
		t.Fatalf("ParseGems failed: %v", err)
	}

	if len(gems) != 2 {
		t.Fatalf("Expected 2 gems, got %d", len(gems))
	}

	cyclone := gems[0]
	if cyclone.Name != "Cyclone" {
		t.Errorf("Expected gem name 'Cyclone', got '%s'", cyclone.Name)
	}
	if cyclone.Level != 21 {
		t.Errorf("Expected gem level 21, got %d", cyclone.Level)
	}
	if cyclone.Quality != 20 {
		t.Errorf("Expected gem quality 20, got %d", cyclone.Quality)
	}

	brutality := gems[1]
	if brutality.Name != "Brutality Support" {
		t.Errorf("Expected gem name 'Brutality Support', got '%s'", brutality.Name)
	}
}

func TestParseItemWithVariants(t *testing.T) {
	xmlData := `<?xml version="1.0" encoding="UTF-8"?>
<PathOfBuilding>
	<Items activeItemSet="1">
		<Item id="1" variant="2">
Rarity: UNIQUE
Atziri's Promise
Amethyst Flask
Variant: Pre 2.6.0
Variant: Current
Selected Variant: 2
Implicits: 1
+35% to Chaos Resistance
{variant:1}Gain 15% of Physical Damage as Extra Chaos Damage during effect
{variant:2}Gain 15% of Elemental Damage as Extra Chaos Damage during effect
2% of Chaos Damage Leeched as Life during Effect
Gain 20% of Physical Damage as Extra Chaos Damage during effect
		</Item>
		<ItemSet id="1">
			<Slot name="Flask 1" itemId="1"/>
		</ItemSet>
	</Items>
	<Skills></Skills>
</PathOfBuilding>`

	items, err := ParseItems(xmlData, 0)
	if err != nil {
		t.Fatalf("ParseItems failed: %v", err)
	}

	if len(items) != 1 {
		t.Fatalf("Expected 1 item, got %d", len(items))
	}

	flask := items[0]
	if flask.Name != "Atziri's Promise" {
		t.Errorf("Expected 'Atziri's Promise', got '%s'", flask.Name)
	}
	if flask.BaseType != "Amethyst Flask" {
		t.Errorf("Expected 'Amethyst Flask', got '%s'", flask.BaseType)
	}
	if flask.Slot != "Flask 1" {
		t.Errorf("Expected 'Flask 1', got '%s'", flask.Slot)
	}
	if flask.Variant != "2" {
		t.Errorf("Expected variant '2', got '%s'", flask.Variant)
	}
}

func TestDecodeUrlSafeBase64(t *testing.T) {
	// Test that the decode function handles URL-safe base64 correctly
	// We can't test with a real PoB code without having one, but we can test
	// the base64 character replacement logic
	_, err := Decode("not-valid-pob-code")
	if err == nil {
		t.Error("Expected error for invalid PoB code")
	}

	// Empty input
	_, err = Decode("")
	if err == nil {
		t.Error("Expected error for empty input")
	}
}

func TestMultipleItemSetsAndSkillSets(t *testing.T) {
	xmlData := `<?xml version="1.0" encoding="UTF-8"?>
<PathOfBuilding>
	<Items activeItemSet="2">
		<Item id="1">
Rarity: UNIQUE
Headhunter
Leather Belt
Implicits: 1
+40 to maximum Life
		</Item>
		<Item id="2">
Rarity: UNIQUE
Mageblood
Heavy Belt
Implicits: 1
+28 to Strength
		</Item>
		<Item id="3">
Rarity: RARE
Havoc Veil
Vaal Regalia
Implicits: 0
+97 to maximum Life
		</Item>
		<ItemSet id="1" title="Leveling">
			<Slot name="Belt" itemId="1"/>
		</ItemSet>
		<ItemSet id="2" title="Endgame">
			<Slot name="Belt" itemId="2"/>
			<Slot name="Body Armour" itemId="3"/>
		</ItemSet>
	</Items>
	<Skills activeSkillSet="2">
		<SkillSet id="1" title="Leveling">
			<Skill enabled="true" slot="Body Armour">
				<Gem nameSpec="Spark" level="20" quality="20" qualityId="Default" enabled="true"/>
			</Skill>
		</SkillSet>
		<SkillSet id="2" title="Endgame">
			<Skill enabled="true" slot="Body Armour">
				<Gem nameSpec="Cyclone" level="21" quality="23" qualityId="Default" enabled="true"/>
				<Gem nameSpec="Brutality Support" level="20" quality="20" qualityId="Default" enabled="true"/>
			</Skill>
		</SkillSet>
	</Skills>
</PathOfBuilding>`

	// -- ExtractItemSets --
	itemSets, activeItemSet, err := ExtractItemSets(xmlData)
	if err != nil {
		t.Fatalf("ExtractItemSets failed: %v", err)
	}
	if len(itemSets) != 2 {
		t.Fatalf("Expected 2 item sets, got %d", len(itemSets))
	}
	if activeItemSet != 2 {
		t.Errorf("Expected activeItemSet=2, got %d", activeItemSet)
	}
	if itemSets[0].Title != "Leveling" {
		t.Errorf("Expected first item set title 'Leveling', got '%s'", itemSets[0].Title)
	}
	if itemSets[1].Title != "Endgame" {
		t.Errorf("Expected second item set title 'Endgame', got '%s'", itemSets[1].Title)
	}

	// -- ExtractSkillSets --
	skillSets, activeSkillSet, err := ExtractSkillSets(xmlData)
	if err != nil {
		t.Fatalf("ExtractSkillSets failed: %v", err)
	}
	if len(skillSets) != 2 {
		t.Fatalf("Expected 2 skill sets, got %d", len(skillSets))
	}
	if activeSkillSet != 2 {
		t.Errorf("Expected activeSkillSet=2, got %d", activeSkillSet)
	}

	// -- ParseItems with specific set --
	// Set 1 (Leveling): only Belt equipped
	items1, err := ParseItems(xmlData, 1)
	if err != nil {
		t.Fatalf("ParseItems(set 1) failed: %v", err)
	}
	beltCount := 0
	bodyCount := 0
	for _, it := range items1 {
		if it.Slot == "Belt" {
			beltCount++
		}
		if it.Slot == "Body Armour" {
			bodyCount++
		}
	}
	if beltCount != 1 {
		t.Errorf("Set 1: expected 1 Belt slot, got %d", beltCount)
	}
	if bodyCount != 0 {
		t.Errorf("Set 1: expected 0 Body Armour slots, got %d", bodyCount)
	}

	// Set 2 (Endgame): Belt + Body Armour equipped
	items2, err := ParseItems(xmlData, 2)
	if err != nil {
		t.Fatalf("ParseItems(set 2) failed: %v", err)
	}
	beltCount = 0
	bodyCount = 0
	for _, it := range items2 {
		if it.Slot == "Belt" {
			beltCount++
		}
		if it.Slot == "Body Armour" {
			bodyCount++
		}
	}
	if beltCount != 1 {
		t.Errorf("Set 2: expected 1 Belt slot, got %d", beltCount)
	}
	if bodyCount != 1 {
		t.Errorf("Set 2: expected 1 Body Armour slot, got %d", bodyCount)
	}

	// Set 0 (default) should use activeItemSet=2
	items0, err := ParseItems(xmlData, 0)
	if err != nil {
		t.Fatalf("ParseItems(set 0) failed: %v", err)
	}
	bodyCount = 0
	for _, it := range items0 {
		if it.Slot == "Body Armour" {
			bodyCount++
		}
	}
	if bodyCount != 1 {
		t.Errorf("Set 0 (default=2): expected 1 Body Armour slot, got %d", bodyCount)
	}

	// -- ParseGems with specific set --
	// Set 1 (Leveling): only Spark
	gems1, err := ParseGems(xmlData, 1)
	if err != nil {
		t.Fatalf("ParseGems(set 1) failed: %v", err)
	}
	if len(gems1) != 1 {
		t.Fatalf("Set 1: expected 1 gem, got %d", len(gems1))
	}
	if gems1[0].Name != "Spark" {
		t.Errorf("Set 1: expected gem 'Spark', got '%s'", gems1[0].Name)
	}

	// Set 2 (Endgame): Cyclone + Brutality
	gems2, err := ParseGems(xmlData, 2)
	if err != nil {
		t.Fatalf("ParseGems(set 2) failed: %v", err)
	}
	if len(gems2) != 2 {
		t.Fatalf("Set 2: expected 2 gems, got %d", len(gems2))
	}
	if gems2[0].Name != "Cyclone" {
		t.Errorf("Set 2: expected first gem 'Cyclone', got '%s'", gems2[0].Name)
	}

	// Set 0 (default) should use activeSkillSet=2
	gems0, err := ParseGems(xmlData, 0)
	if err != nil {
		t.Fatalf("ParseGems(set 0) failed: %v", err)
	}
	if len(gems0) != 2 {
		t.Fatalf("Set 0 (default=2): expected 2 gems, got %d", len(gems0))
	}
}
