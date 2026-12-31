package content

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Export is everything downloaded from one VK wall, except the texts and the
// media: those stay in their files.
type Export struct {
	Root          string              // the export folder
	SourceGroupID int64               // whose wall it is, as in its addresses: -1 in wall-1_2
	Posts         []Post              // in the order of the manifest
	Comments      map[int64][]Comment // by post id
	Groups        map[int64]Group     // names of groups and of some people
	Linked        Linked              // what the VK links in the texts point to
}

// Load reads the export in the folder root.
func Load(root string) (*Export, error) {
	m, err := loadManifest(root)
	if err != nil {
		return nil, err
	}
	comments, err := loadComments(root)
	if err != nil {
		return nil, err
	}
	groups, err := loadGroups(root)
	if err != nil {
		return nil, err
	}
	linked, err := loadLinked(root)
	if err != nil {
		return nil, err
	}
	return &Export{Root: root, SourceGroupID: m.SourceGroupID, Posts: m.Posts, Comments: comments, Groups: groups, Linked: linked}, nil
}

// FindPost returns the post that the address wall<key> points to: one of this
// wall or a linked one of another. ok is false when the export has no such post.
func (e *Export) FindPost(key string) (post LinkedPost, ok bool) {
	if p, ok := e.Linked.Posts[key]; ok {
		return p, true
	}
	sourceGroupIDPart, idPart, _ := strings.Cut(key, "_")
	sourceGroupID, err1 := strconv.ParseInt(sourceGroupIDPart, 10, 64)
	id, err2 := strconv.ParseInt(idPart, 10, 64)
	if err1 != nil || err2 != nil || sourceGroupID != e.SourceGroupID {
		return LinkedPost{}, false
	}
	i := slices.IndexFunc(e.Posts, func(p Post) bool { return p.ID == id })
	if i < 0 {
		return LinkedPost{}, false
	}
	return LinkedPost{Post: e.Posts[i], From: &sourceGroupID}, true
}

// manifest is manifest.json.
type manifest struct {
	SourceGroupID int64  `json:"source_group_id"`
	Posts         []Post `json:"posts"`
}

func loadManifest(root string) (manifest, error) {
	data, err := os.ReadFile(filepath.Join(root, "manifest.json"))
	if err != nil {
		return manifest{}, fmt.Errorf("read manifest: %w", err)
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return manifest{}, fmt.Errorf("unmarshal manifest: %w", err)
	}
	if m.SourceGroupID == 0 {
		return manifest{}, errors.New("manifest has no source_group_id")
	}
	return m, nil
}
