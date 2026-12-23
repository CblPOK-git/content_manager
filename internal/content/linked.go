package content

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// LinkedPost is a VK post that the texts link to.
type LinkedPost struct {
	Post
	From *int64 `json:"from"` // the group it is from, nil for a person's page
}

// LinkedPhoto is a VK photo that the texts link to.
type LinkedPhoto struct {
	File string `json:"file"` // relative to the export root
}

// Linked holds what the VK links in the texts point to, except the posts of the
// wall itself: see Export.FindPost. Keys are as in the address: "-1_2" for
// vk.com/wall-1_2 and vk.com/photo-1_2.
type Linked struct {
	Posts    map[string]LinkedPost  `json:"posts"`
	Photos   map[string]LinkedPhoto `json:"photos"`
	Problems map[string]Problem     `json:"problems"` // VK did not give these
}

// loadLinked reads linked.json. An export of a wall without links has none.
func loadLinked(root string) (Linked, error) {
	data, err := os.ReadFile(filepath.Join(root, "linked.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return Linked{}, nil
	}
	if err != nil {
		return Linked{}, fmt.Errorf("read linked: %w", err)
	}
	var l Linked
	if err := json.Unmarshal(data, &l); err != nil {
		return Linked{}, fmt.Errorf("unmarshal linked: %w", err)
	}
	return l, nil
}
