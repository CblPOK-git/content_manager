package content

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Comment is a comment under a post. Comments of a post come as a flat list;
// Thread and ReplyTo tell how they are nested.
type Comment struct {
	ID           int64        `json:"id"`
	Date         int64        `json:"date"`
	From         *int64       `json:"from"` // a person's number, a negative group id, or nil if deleted
	Text         string       `json:"text"`
	Likes        int64        `json:"likes"`
	ReplyTo      *int64       `json:"reply_to"`      // the comment it answers
	ReplyToUser  *int64       `json:"reply_to_user"` // the author of that comment
	Thread       *int64       `json:"thread"`        // the top comment of the thread, nil for a top-level one
	ByPostAuthor bool         `json:"by_post_author"`
	Deleted      bool         `json:"deleted"`
	Dir          string       `json:"dir"` // exists only if the comment has files
	Attachments  []Attachment `json:"attachments"`
	Problems     []Problem    `json:"problems"`
}

// LoadComments reads comments.json and returns the comments by post id.
func LoadComments(root string) (map[int64][]Comment, error) {
	data, err := os.ReadFile(filepath.Join(root, "comments.json"))
	if err != nil {
		return nil, fmt.Errorf("read comments: %w", err)
	}
	var file struct {
		Comments map[int64][]Comment `json:"comments"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("unmarshal comments: %w", err)
	}
	for postID, cs := range file.Comments {
		if err := checkThreads(cs); err != nil {
			return nil, fmt.Errorf("post %d: %w", postID, err)
		}
	}
	return file.Comments, nil
}

// checkThreads makes sure every thread points to a comment of the same post.
// The export guarantees it, so a miss means a broken export; the code that
// builds threads relies on it.
func checkThreads(cs []Comment) error {
	ids := make(map[int64]bool, len(cs))
	for _, c := range cs {
		ids[c.ID] = true
	}
	for _, c := range cs {
		if c.Thread != nil && !ids[*c.Thread] {
			return fmt.Errorf("comment %d: thread %d not found", c.ID, *c.Thread)
		}
	}
	return nil
}

// MissingCommentFiles returns attachment files of the comment absent from its folder.
func MissingCommentFiles(root string, c Comment) []string {
	return missingFiles(filepath.Join(root, c.Dir), c.Attachments)
}

// RestoreDeleted adds a deleted stand-in for every comment that is replied
// to but missing from the export, right before its first reply.
func RestoreDeleted(cs []Comment) []Comment {
	seen := map[int64]bool{}
	var allComments []Comment
	for _, c := range cs {
		if c.ReplyTo != nil && !seen[*c.ReplyTo] {
			allComments = append(
				allComments,
				Comment{
					ID:      *c.ReplyTo,
					Date:    c.Date,
					From:    c.ReplyToUser,
					Thread:  c.Thread,
					Text:    "",
					Deleted: true,
				},
			)
			seen[*c.ReplyTo] = true
		}
		seen[c.ID] = true
		allComments = append(allComments, c)
	}
	return allComments
}

// ThreadOrder puts every top-level comment right before its replies.
func ThreadOrder(cs []Comment) []Comment {
	threads := map[int64][]Comment{}

	for _, c := range cs {
		if c.Thread != nil {
			threads[*c.Thread] = append(threads[*c.Thread], c)
		}
	}

	var result []Comment

	for _, c := range cs {
		if c.Thread == nil {
			result = append(result, c)
			result = append(result, threads[c.ID]...)
		}
	}

	return result
}
