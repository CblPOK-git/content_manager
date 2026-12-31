package storage

import (
	"context"
	"testing"
	"time"

	"github.com/cblpok-git/content_manager/internal/moderation"
)

func TestLabels(t *testing.T) {
	s, random := newTestStorage(t)
	ctx := context.Background()
	// the same post id on two walls
	post, namesake := moderation.Post{SourceGroupID: random, ID: 1}, moderation.Post{SourceGroupID: random + 1, ID: 1}
	t.Cleanup(func() {
		if _, err := s.pool.Exec(ctx, "DELETE FROM post_labels WHERE source_group_id IN ($1, $2)", post.SourceGroupID, namesake.SourceGroupID); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})

	steps := []struct {
		name, from, to string
		wantOK         bool
		wantLabel      string
	}{
		{"change of nothing", "ad", "mine", false, ""},
		{"first", "", "bad", true, "bad"},
		{"late first", "", "ok", false, "bad"},
		{"change from another label", "ad", "ok", false, "bad"},
		{"change", "bad", "ok", true, "ok"},
	}
	for _, st := range steps {
		ok, err := s.SetLabel(ctx, post, st.from, st.to)
		if err != nil || ok != st.wantOK {
			t.Errorf("%s: SetLabel = %v, %v, want %v", st.name, ok, err, st.wantOK)
		}
		if got, err := s.PostLabel(ctx, post); err != nil || got.Label != st.wantLabel {
			t.Errorf("%s: PostLabel = %q, %v, want %q", st.name, got.Label, err, st.wantLabel)
		}
	}
	if got, err := s.PostLabel(ctx, namesake); err != nil || got.Label != "" {
		t.Errorf("post of another wall: PostLabel = %q, %v, want none", got.Label, err)
	}
	if got, err := s.PostLabel(ctx, post); err != nil || time.Since(got.At).Abs() > time.Minute {
		t.Errorf("decided at %v, %v, want just now", got.At, err)
	}
}
