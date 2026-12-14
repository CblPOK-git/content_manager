package content

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Group is a comment author with a name: a VK group or public, or one of the
// few people the export calls by name instead of "комментатор N".
type Group struct {
	Name        string  `json:"name"`
	ScreenName  string  `json:"screen_name"`
	Type        string  `json:"type"`        // "group", "page" or "person"
	Deactivated *string `json:"deactivated"` // "banned", "deleted", or nil when active
}

// LoadGroups reads groups.json and returns the groups by id: negative for
// groups, the commenter number for people.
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
