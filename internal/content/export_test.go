package content

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	e, err := Load(testRoot)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if e.Root != testRoot || e.SourceGroupID != -1 || len(e.Posts) == 0 || len(e.Comments) == 0 || len(e.Groups) == 0 {
		t.Errorf("Load = root %q, sourceGroupID %d, %d posts, %d commented, %d groups; want all of them set",
			e.Root, e.SourceGroupID, len(e.Posts), len(e.Comments), len(e.Groups))
	}
}

// A broken part fails the whole: half an export must not be published.
func TestLoadBrokenPart(t *testing.T) {
	for _, name := range []string{"manifest.json", "comments.json", "groups.json", "linked.json"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.CopyFS(root, os.DirFS(testRoot)); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(root); err != nil {
				t.Fatalf("the whole export: %v", err)
			}
			writeFile(t, filepath.Join(root, name), "{")
			if _, err := Load(root); err == nil {
				t.Error("want an error")
			}
		})
	}
}
