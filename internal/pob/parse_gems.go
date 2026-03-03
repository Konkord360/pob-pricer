package pob

import (
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"github.com/konrad/pob-pricer/internal/models"
)

type xmlSkills struct {
	XMLName xml.Name     `xml:"PathOfBuilding"`
	Skills  xmlSkillsTab `xml:"Skills"`
}

type xmlSkillsTab struct {
	ActiveSkillSet    int           `xml:"activeSkillSet,attr"`
	DefaultGemLevel   string        `xml:"defaultGemLevel,attr"`
	DefaultGemQuality string        `xml:"defaultGemQuality,attr"`
	SkillSets         []xmlSkillSet `xml:"SkillSet"`
	// Some older PoB codes have <Skill> directly under <Skills> without <SkillSet>
	DirectSkills []xmlSkill `xml:"Skill"`
}

type xmlSkillSet struct {
	ID     int        `xml:"id,attr"`
	Title  string     `xml:"title,attr"`
	Skills []xmlSkill `xml:"Skill"`
}

type xmlSkill struct {
	Enabled         string   `xml:"enabled,attr"`
	Slot            string   `xml:"slot,attr"`
	Label           string   `xml:"label,attr"`
	MainActiveSkill int      `xml:"mainActiveSkill,attr"`
	IncludeInDPS    string   `xml:"includeInFullDPS,attr"`
	Gems            []xmlGem `xml:"Gem"`
}

type xmlGem struct {
	NameSpec  string `xml:"nameSpec,attr"`
	GemID     string `xml:"gemId,attr"`
	Level     string `xml:"level,attr"`
	Quality   string `xml:"quality,attr"`
	QualityID string `xml:"qualityId,attr"`
	Enabled   string `xml:"enabled,attr"`
	Count     string `xml:"count,attr"`
	SkillID   string `xml:"skillId,attr"`
}

// ExtractSkillSets parses the XML and returns the available skill sets together
// with the active skill set ID stored in the build.
func ExtractSkillSets(xmlData string) ([]SetInfo, int, error) {
	var p xmlSkills
	if err := xml.Unmarshal([]byte(xmlData), &p); err != nil {
		return nil, 0, fmt.Errorf("xml unmarshal failed: %w", err)
	}
	var sets []SetInfo
	for _, ss := range p.Skills.SkillSets {
		title := ss.Title
		if title == "" {
			title = fmt.Sprintf("Set %d", ss.ID)
		}
		sets = append(sets, SetInfo{ID: ss.ID, Title: title})
	}
	// If there are no skill sets but there are direct skills, return a
	// synthetic single set so callers always have something to work with.
	if len(sets) == 0 && len(p.Skills.DirectSkills) > 0 {
		sets = append(sets, SetInfo{ID: 0, Title: "Default"})
	}
	return sets, p.Skills.ActiveSkillSet, nil
}

// ParseGems parses the <Skills> section from PoB XML and returns a slice of Gem models.
// skillSetID selects which skill set to use. If 0, the build's activeSkillSet
// is used. If that is also 0, the first skill set is used. For older PoB
// codes with DirectSkills (no SkillSet wrapper), the ID is ignored.
func ParseGems(xmlData string, skillSetID int) ([]models.Gem, error) {
	var pob xmlSkills
	if err := xml.Unmarshal([]byte(xmlData), &pob); err != nil {
		return nil, fmt.Errorf("xml unmarshal failed: %w", err)
	}

	var allSkills []xmlSkill

	// Resolve which skill set to use
	targetID := skillSetID
	if targetID == 0 {
		targetID = pob.Skills.ActiveSkillSet
	}

	if len(pob.Skills.SkillSets) > 0 {
		found := false
		for _, skillSet := range pob.Skills.SkillSets {
			if targetID > 0 && skillSet.ID != targetID {
				continue
			}
			allSkills = append(allSkills, skillSet.Skills...)
			found = true
			break
		}
		// Fallback: if no matching set found, use first set
		if !found && len(pob.Skills.SkillSets) > 0 {
			allSkills = append(allSkills, pob.Skills.SkillSets[0].Skills...)
		}
	}

	// Also collect direct skills (older PoB format)
	allSkills = append(allSkills, pob.Skills.DirectSkills...)

	// Deduplicate gems by name+level+quality
	seen := make(map[string]bool)
	var gems []models.Gem

	for _, skill := range allSkills {
		for _, xmlGem := range skill.Gems {
			if xmlGem.NameSpec == "" {
				continue
			}

			level := 20 // default
			if xmlGem.Level != "" {
				if v, err := strconv.Atoi(xmlGem.Level); err == nil {
					level = v
				}
			}

			quality := 0
			if xmlGem.Quality != "" {
				if v, err := strconv.Atoi(xmlGem.Quality); err == nil {
					quality = v
				}
			}

			qualityID := "Default"
			if xmlGem.QualityID != "" {
				qualityID = xmlGem.QualityID
			}

			enabled := true
			if strings.ToLower(xmlGem.Enabled) == "false" {
				enabled = false
			}

			// Dedupe key
			key := fmt.Sprintf("%s|%d|%d|%s", xmlGem.NameSpec, level, quality, qualityID)
			if seen[key] {
				continue
			}
			seen[key] = true

			gems = append(gems, models.Gem{
				Name:          xmlGem.NameSpec,
				Level:         level,
				Quality:       quality,
				QualityID:     qualityID,
				Enabled:       enabled,
				Group:         skill.Slot,
				Included:      true,
				SearchLevel:   level,
				SearchQuality: quality,
			})
		}
	}

	return gems, nil
}
