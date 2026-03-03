package builds

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/konrad/pob-pricer/internal/models"
)

// SavedBuild represents a build saved to disk.
type SavedBuild struct {
	Name             string             `json:"name"`
	PoBCode          string             `json:"pob_code"`
	CreatedAt        time.Time          `json:"created_at"`
	ActiveItemSetID  int                `json:"active_item_set_id,omitempty"`
	ActiveSkillSetID int                `json:"active_skill_set_id,omitempty"`
	CachedResult     *CachedPriceResult `json:"cached_result,omitempty"`
}

// CachedPriceResult holds cached pricing data for a build.
type CachedPriceResult struct {
	Gems        []models.Gem  `json:"gems"`
	Uniques     []models.Item `json:"uniques"`
	Rares       []models.Item `json:"rares"`
	DivinePrice float64       `json:"divine_price"`
	League      string        `json:"league"`
	PricedAt    time.Time     `json:"priced_at"`
}

// buildsDir returns the directory where builds are stored.
// Creates it if it doesn't exist.
func buildsDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine home directory: %w", err)
	}
	dir := filepath.Join(home, ".config", "pob-pricer", "builds")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("cannot create builds directory: %w", err)
	}
	return dir, nil
}

// slugify converts a build name to a safe filename.
var slugRe = regexp.MustCompile(`[^a-zA-Z0-9]+`)

func slugify(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = slugRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		s = "build"
	}
	return s
}

// buildPath returns the file path for a build with the given name.
func buildPath(dir, name string) string {
	return filepath.Join(dir, slugify(name)+".json")
}

// ListBuilds returns all saved builds, sorted by creation time (newest first).
func ListBuilds() ([]SavedBuild, error) {
	dir, err := buildsDir()
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("cannot read builds directory: %w", err)
	}

	var builds []SavedBuild
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue // skip unreadable files
		}
		var b SavedBuild
		if err := json.Unmarshal(data, &b); err != nil {
			continue // skip malformed files
		}
		builds = append(builds, b)
	}

	sort.Slice(builds, func(i, j int) bool {
		return builds[i].CreatedAt.After(builds[j].CreatedAt)
	})

	return builds, nil
}

// SaveBuild saves a build to disk. If a build with the same name exists, it is overwritten.
func SaveBuild(b SavedBuild) error {
	dir, err := buildsDir()
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return fmt.Errorf("cannot marshal build: %w", err)
	}

	path := buildPath(dir, b.Name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("cannot write build file: %w", err)
	}

	return nil
}

// DeleteBuild removes a saved build by name.
func DeleteBuild(name string) error {
	dir, err := buildsDir()
	if err != nil {
		return err
	}

	path := buildPath(dir, name)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("cannot delete build: %w", err)
	}

	return nil
}

// LoadBuild loads a single build by name.
func LoadBuild(name string) (*SavedBuild, error) {
	dir, err := buildsDir()
	if err != nil {
		return nil, err
	}

	path := buildPath(dir, name)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read build: %w", err)
	}

	var b SavedBuild
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, fmt.Errorf("cannot parse build: %w", err)
	}

	return &b, nil
}
