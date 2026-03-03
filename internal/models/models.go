package models

// Rarity represents an item's rarity level.
type Rarity string

const (
	RarityNormal Rarity = "NORMAL"
	RarityMagic  Rarity = "MAGIC"
	RarityRare   Rarity = "RARE"
	RarityUnique Rarity = "UNIQUE"
	RarityRelic  Rarity = "RELIC"
)

// ModType categorises a modifier line on an item.
type ModType string

const (
	ModTypeImplicit  ModType = "implicit"
	ModTypeExplicit  ModType = "explicit"
	ModTypeCrafted   ModType = "crafted"
	ModTypeFractured ModType = "fractured"
	ModTypeEnchant   ModType = "enchant"
	ModTypeSynthesis ModType = "synthesis"
	ModTypeScourge   ModType = "scourge"
	ModTypeCrucible  ModType = "crucible"
)

// Mod is a single modifier on an item.
type Mod struct {
	Text    string  // The raw text, e.g. "+67 to maximum Life"
	Type    ModType // implicit, explicit, crafted, etc.
	Values  []float64
	Enabled bool // Whether this mod is included in trade search
}

// Item represents an equipped item parsed from PoB XML.
type Item struct {
	ID         int
	Rarity     Rarity
	Name       string // For uniques: the unique name. For rares: the random name.
	BaseType   string // e.g. "Leather Belt", "Vaal Regalia"
	Slot       string // e.g. "Helmet", "Body Armour", "Ring 1"
	ItemLvl    int
	Quality    int
	Sockets    string
	Mods       []Mod
	Corrupted  bool
	Influenced []string // e.g. "Shaper", "Elder"
	Variant    string

	// Search options
	BaseTypeEnabled  bool   // Whether to include base type in trade search (default true)
	CategoryOverride string `json:"category_override,omitempty"` // Manual trade category override (empty = auto-detect)

	// Pricing results
	PriceMin      float64 // In chaos
	PriceMax      float64 // In chaos (same as PriceMin for exact prices)
	PriceCurrency string  // "chaos", "divine", etc.
	Priced        bool
	PriceError    string
	Included      bool   // Whether item is included in build total
	TradeURL      string // URL to the trade search results
}

// Gem represents a skill gem parsed from PoB XML.
type Gem struct {
	Name      string // e.g. "Cyclone", "Brutality Support"
	Level     int
	Quality   int
	QualityID string // "Default", "Alternate1", "Alternate2", "Alternate3"
	Enabled   bool
	Group     string // Slot it's socketed in, e.g. "Body Armour"

	// Search overrides (default to Level/Quality from PoB)
	SearchLevel   int // Min level for poe.ninja lookup
	SearchQuality int // Min quality for poe.ninja lookup

	// Pricing results
	Price      float64
	Priced     bool
	PriceError string
	Included   bool
	TradeURL   string // URL to poe.ninja detail page
}

// BuildData holds all parsed data from a PoB export.
type BuildData struct {
	Items []Item
	Gems  []Gem
}

// PriceResult holds the combined pricing output.
type PriceResult struct {
	Gems    []Gem
	Uniques []Item
	Rares   []Item

	GemTotal     float64
	UniqueTotal  float64
	RareMinTotal float64
	RareMaxTotal float64
	GrandTotal   float64

	DivinePrice float64 // Chaos per divine orb
	League      string
}
