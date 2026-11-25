package publisher

import (
	"slices"
	"testing"

	"github.com/cblpok-git/content_manager/internal/content"
)

func TestNextPost(t *testing.T) {
	// deliberately not in id order: NextPost must not rely on the manifest order
	posts := []content.Post{
		{ID: 30},
		{ID: 5, IsAd: true},
		{ID: 10},
		{ID: 20},
	}

	tests := []struct {
		name   string
		posts  []content.Post
		taken  map[int64]bool
		wantID int64
		wantOK bool
	}{
		{"nothing taken: the smallest id", posts, nil, 10, true},
		{"skips taken", posts, map[int64]bool{10: true}, 20, true},
		{"an ad is never chosen, even with the smallest id", posts, nil, 10, true},
		{"taken ids not in the archive do not matter", posts, map[int64]bool{999: true}, 10, true},
		{"a hole in the middle is filled first", posts, map[int64]bool{10: true, 30: true}, 20, true},
		{"the last one left", posts, map[int64]bool{10: true, 20: true}, 30, true},
		{"everything taken", posts, map[int64]bool{10: true, 20: true, 30: true}, 0, false},
		{"only ads left", []content.Post{{ID: 1, IsAd: true}}, nil, 0, false},
		{"empty archive", nil, nil, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := NextPost(tt.posts, tt.taken)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if ok && got.ID != tt.wantID {
				t.Errorf("post = %d, want %d", got.ID, tt.wantID)
			}
		})
	}
}

// NextPost picks a post, it must not reorder the caller's slice.
func TestNextPostKeepsInput(t *testing.T) {
	posts := []content.Post{{ID: 3}, {ID: 1}, {ID: 2}}
	before := slices.Clone(posts)

	NextPost(posts, nil)

	if !slices.EqualFunc(posts, before, func(a, b content.Post) bool { return a.ID == b.ID }) {
		t.Errorf("posts reordered: %v, was %v", ids(posts), ids(before))
	}
}

func ids(posts []content.Post) []int64 {
	var out []int64
	for _, p := range posts {
		out = append(out, p.ID)
	}
	return out
}
