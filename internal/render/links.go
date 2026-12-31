package render

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/cblpok-git/content_manager/internal/content"
	"github.com/cblpok-git/content_manager/internal/vkmarkup"
)

// linkDepth is how far links are followed: a linked post may link to another
// one. The export goes no further.
const linkDepth = 2

// links quotes the VK posts and photos that a post or a comment links to.
type links struct {
	r    *Renderer
	self int64           // the post they are under: not quoted to itself
	seen map[string]bool // a thing linked to twice is quoted once
}

func (r *Renderer) newLinks(self int64) *links {
	return &links{r: r, self: self, seen: map[string]bool{}}
}

// find looks the target of a link up in the export.
func (l *links) find(ref vkmarkup.Ref) (photo content.LinkedPhoto, post content.LinkedPost, ok bool) {
	if ref.Photo {
		photo, ok = l.r.export.Linked.Photos[ref.Key]
		return photo, post, ok
	}
	post, ok = l.r.export.FindPost(ref.Key)
	if ok && ref.Key == fmt.Sprintf("%d_%d", l.r.export.SourceGroupID, l.self) {
		return photo, post, false
	}
	return photo, post, ok
}

// quote renders the targets of the links in texts one under another. A link
// with no target in the export stays just a link.
func (l *links) quote(texts []string, idPrefix string, depth int) (block, error) {
	var out block
	if depth == 0 {
		return out, nil
	}
	n := 0
	for _, ref := range vkmarkup.Refs(vkmarkup.ToPlain(strings.Join(texts, "\n"))) {
		photo, post, ok := l.find(ref)
		key := fmt.Sprint(ref.Photo, ref.Key)
		if !ok || l.seen[key] {
			continue
		}
		l.seen[key] = true
		id := idPrefix + "l" + strconv.Itoa(n)
		n++

		if ref.Photo {
			f := File{Path: filepath.Join(l.r.export.Root, photo.File), Type: MediaPhoto, ID: id}
			out.add(block{text: mediaLink(f), files: []File{f}})
			continue
		}

		quoted, sources, err := l.quotePost(post, id)
		if err != nil {
			return block{}, fmt.Errorf("linked post %s: %w", ref.Key, err)
		}
		out.add(quoted)

		further, err := l.quote(sources, id, depth-1)
		if err != nil {
			return block{}, err
		}
		out.add(further)
	}
	return out, nil
}

// quotePost renders one linked post. sources are its texts and link cards,
// where further links may be.
func (l *links) quotePost(post content.LinkedPost, idPrefix string) (quoted block, sources []string, err error) {
	root := l.r.export.Root
	text, repostTexts, err := content.ReadTexts(root, post.Post)
	if err != nil {
		return block{}, nil, err
	}
	attachments, tooBig, err := l.dropBigDocs(post.Post)
	if err != nil {
		return block{}, nil, err
	}
	as := content.Repost{Attachments: attachments, Problems: post.Problems, Repost: post.Repost}
	if post.From != nil {
		if name := l.r.export.Groups[*post.From].Name; name != "" {
			as.FromName = &name
		}
	}
	texts := append([]string{embedTextAttachments(withEvent(post.Post, text), tooBig)}, repostTexts...)
	quoted, err = quoteBlock(filepath.Join(root, post.Dir), as, texts, linkedHeader, idPrefix)
	if err != nil {
		return block{}, nil, err
	}
	return quoted, append(texts, cardURLs(post.Post)...), nil
}

// dropBigDocs replaces the biggest documents of a linked post with a line of
// text each until the rest can be sent. Unlike a video, a document cannot be
// made smaller, and the comment that links to it is worth more than the file.
func (l *links) dropBigDocs(p content.Post) (atts []content.Attachment, lines []string, err error) {
	atts = slices.Clone(p.Attachments)
	for {
		total, biggest, biggestSize := int64(0), -1, int64(0)
		for i, a := range atts {
			if a.Type != "doc" || a.Animation {
				continue
			}
			info, err := os.Stat(filepath.Join(l.r.export.Root, p.Dir, a.File))
			if err != nil {
				return nil, nil, fmt.Errorf("missing file: %w", err)
			}
			total += info.Size()
			if info.Size() > biggestSize {
				biggest, biggestSize = i, info.Size()
			}
		}
		if total <= maxLinkedDocs {
			return atts, lines, nil
		}
		lines = append(lines, fmt.Sprintf("[файл не влез: %s, %d МБ]", displayName(atts[biggest]), biggestSize/1_000_000))
		atts = slices.Delete(atts, biggest, biggest+1)
	}
}

// maxLinkedDocs leaves some room for the photos.
const maxLinkedDocs = MaxUploadBytes - 3_000_000

// cardURLs returns the addresses of the link cards of a post and its
// originals: a link may be only there.
func cardURLs(p content.Post) []string {
	atts := slices.Clone(p.Attachments)
	for _, r := range p.Originals() {
		atts = append(atts, r.Attachments...)
	}
	return linkURLs(atts)
}

func linkURLs(atts []content.Attachment) []string {
	var urls []string
	for _, a := range atts {
		if a.Type == "link" {
			urls = append(urls, a.URL)
		}
	}
	return urls
}

// dropQuotedCards removes the link cards that only repeat an address from the
// text when its target is quoted below anyway.
func (l *links) dropQuotedCards(atts []content.Attachment, text string) []content.Attachment {
	inText := vkmarkup.Refs(vkmarkup.ToPlain(text))
	return slices.DeleteFunc(slices.Clone(atts), func(a content.Attachment) bool {
		if a.Type != "link" {
			return false
		}
		refs := vkmarkup.Refs(a.URL)
		if len(refs) != 1 || !slices.Contains(inText, refs[0]) {
			return false
		}
		_, _, ok := l.find(refs[0])
		return ok
	})
}
