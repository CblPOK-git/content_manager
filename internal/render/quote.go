package render

import (
	"fmt"
	"html"
	"strconv"

	"github.com/cblpok-git/content_manager/internal/content"
	"github.com/cblpok-git/content_manager/internal/vkmarkup"
)

// block is a piece of rich markdown with the files it refers to.
type block struct {
	text  string
	files []File
}

// add puts b below what is already there.
func (to *block) add(b block) {
	to.text = joinBlocks(to.text, b.text)
	to.files = append(to.files, b.files...)
}

// What stands above a quoted post.
const (
	repostHeader = "repost from"
	linkedHeader = "linked post from"
)

// quoteBlock renders somebody else's post inside ours: where it is from, its
// media, text and articles. dir is the folder with its files. texts are its
// own text and then those of its originals. The original of a repost goes under
// it, and so on down. idPrefix keeps the media ids unique when a message has
// several quotes.
func quoteBlock(dir string, r content.Repost, texts []string, header, idPrefix string) (block, error) {
	var out block
	text, rest := "", []string(nil)
	if len(texts) > 0 {
		text, rest = texts[0], texts[1:]
	}
	media, lines, articles, err := splitAttachments(r.Attachments, r.Problems)
	if err != nil {
		return block{}, err
	}
	name := "человек" // the export does not tell who
	if r.FromName != nil {
		name = *r.FromName
	}
	out.add(block{text: "---\n\n<blockquote><cite>" + html.EscapeString(name) + "</cite>" + header + "</blockquote>"})

	for i, a := range media {
		tgType, err := tgMediaType(a)
		if err != nil {
			return block{}, err
		}
		f := mediaFile("", dir, a, tgType, idPrefix+"m"+strconv.Itoa(100+i))
		out.add(block{text: mediaLink(f), files: []File{f}})
	}

	if r.Deleted {
		text = "[" + r.DeletedReason + "]"
	}
	out.add(block{text: htmlQuote(embedTextAttachments(vkmarkup.ToPlain(text), lines))})

	// markdown is not parsed inside the quote, so the articles go after it
	for _, a := range articles {
		article, err := articleBlock(dir, a, idPrefix)
		if err != nil {
			return block{}, err
		}
		out.add(article)
	}

	if r.Repost != nil {
		original, err := quoteBlock(dir, *r.Repost, rest, repostHeader, idPrefix+"r")
		if err != nil {
			return block{}, err
		}
		out.add(original)
	}
	return out, nil
}

// mediaLink refers to an uploaded file from rich markdown, where media must be
// a separate block.
func mediaLink(f File) string {
	return fmt.Sprintf("![](tg://%s?id=%s)", f.Type, f.ID)
}
