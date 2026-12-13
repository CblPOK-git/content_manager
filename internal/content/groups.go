package content

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Group is a VK group or public that wrote comments.
type Group struct {
	Name        string  `json:"name"`
	ScreenName  string  `json:"screen_name"`
	Type        string  `json:"type"`        // "group" or "page"
	Deactivated *string `json:"deactivated"` // "banned", "deleted", or nil when active
}

// LoadGroups reads groups.json and returns the groups by their (negative) id.
func LoadGroups(root string) (map[int64]Group, error) {
	data, err := os.ReadFile(filepath.Join(root, "groups.json"))
	if err != nil {
		return nil, fmt.Errorf("read groups: %w", err)
	}
	var file struct {
		Groups map[int64]Group `json:"groups"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("unmarshal groups: %w", err)
	}
	return file.Groups, nil
}
