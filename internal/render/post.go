package render

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/cblpok-git/content_manager/internal/article"
	"github.com/cblpok-git/content_manager/internal/content"
	"github.com/cblpok-git/content_manager/internal/vkmarkup"
)

func postCaption(p content.Post, text string, loc *time.Location) string {
	delimiter := ""
	if len(text) != 0 {
		delimiter = "\n\n"
	}
	return text + delimiter + postStats(p, loc)
}

// emptyLine starts a paragraph of rich markdown with an empty line: a lone hard
// break. Telegram shows a blank line between paragraphs only as a small gap.
const emptyLine = "\\\n"

// richCaption appends the stats to rich markdown that already has hard breaks.
func richCaption(p content.Post, text string, loc *time.Location) string {
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return postStats(p, loc)
	}
	return text + "\n\n" + emptyLine + postStats(p, loc)
}

// postStats is the bottom line: date, likes, reposts, comments, views.
func postStats(p content.Post, loc *time.Location) string {
	var parts []string
	parts = append(parts, formatDate(p.Date, loc))
	parts = append(parts, "❤️ "+fmt.Sprintf("%d", p.Likes))
	parts = append(parts, "📢 "+fmt.Sprintf("%d", p.Reposts))
	parts = append(parts, "💬 "+fmt.Sprintf("%d", p.Comments))
	if p.Views != nil {
		parts = append(parts, "👁 "+fmt.Sprintf("%d", *p.Views))
	}

	return strings.Join(parts, " · ")

}

// withEvent puts what happened above the text of a post that VK made by itself,
// such as a new avatar: the export has only the verb, "обновило фотографию".
func withEvent(p content.Post, text string) string {
	if p.Event == nil {
		return text
	}
	return joinBlocks("Сообщество "+*p.Event, text)
}

// PlanPost renders a post with its attachments, ready to be sent. The posts and
// photos it links to are quoted under it.
func (r *Renderer) PlanPost(p content.Post, postText string, repostTexts []string) (Message, error) {
	fail := func(err error) (Message, error) {
		return Message{}, fmt.Errorf("post %d: %w", p.ID, err)
	}
	dir := filepath.Join(r.export.Root, p.Dir)
	postText = withEvent(p, postText)

	links := r.newLinks(p.ID)
	media, lines, articles, err := splitAttachments(links.dropQuotedCards(p.Attachments, postText), p.Problems)
	if err != nil {
		return fail(err)
	}
	kind, files, err := planMedia(r.export.Root, p.Dir, media)
	if err != nil {
		return fail(err)
	}

	sources := append([]string{postText}, repostTexts...)
	linked, err := links.quote(append(sources, cardURLs(p)...), "", linkDepth)
	if err != nil {
		return fail(err)
	}

	plainText := vkmarkup.ToPlain(postText)
	caption := postCaption(p, embedTextAttachments(plainText, lines), r.loc)
	if kind == KindVideo && plainText == "" && media[0].Title != "" {
		caption = media[0].Title + "\n" + caption
	}
	if p.Repost == nil && len(articles) == 0 && linked.text == "" && kind != KindRich && fitsIntoOrdinaryMessage(kind, caption) {
		return Message{Kind: kind, Text: caption, Files: files}, nil
	}

	// rich: the media, the text, the articles, the repost, the links, the stats
	var body block
	escaped := make([]string, len(lines))
	for i, l := range lines {
		escaped[i] = vkmarkup.EscapeKeepLinks(l)
	}
	body.add(block{text: embedTextAttachments(vkmarkup.ToRich(postText), escaped)})
	for _, a := range articles {
		article, err := articleBlock(dir, a, "")
		if err != nil {
			return fail(err)
		}
		body.add(article)
	}
	if p.Repost != nil {
		repost, err := quoteBlock(dir, *p.Repost, repostTexts, repostHeader, "")
		if err != nil {
			return fail(fmt.Errorf("repost: %w", err))
		}
		body.add(repost)
	}
	body.add(linked)
	if p.Repost != nil || linked.text != "" {
		body.add(block{text: "---"})
	}

	// the stats go under the text even when all there is above them is media
	var out block
	for _, f := range files {
		out.add(block{text: mediaLink(f), files: []File{f}})
	}
	out.add(block{text: richCaption(p, hardBreaks(body.text), r.loc), files: body.files})
	return Message{Kind: KindRich, Text: out.text, Files: out.files}, nil
}

// mediaIDRe is what Telegram accepts as a rich media id.
var mediaIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// articleBlock turns an exported article (dir is the post folder) into rich
// markdown: a heading with the title, then paragraphs and images in order.
// An image id is its file name without the extension, unique within the post
// folder; idPrefix tells the folders apart.
func articleBlock(dir string, a content.Attachment, idPrefix string) (block, error) {
	f, err := os.Open(filepath.Join(dir, a.File))
	if err != nil {
		return block{}, fmt.Errorf("open article: %w", err)
	}
	defer f.Close()

	art, err := article.Parse(f)
	if err != nil {
		return block{}, fmt.Errorf("article %s: %w", a.File, err)
	}
	title := art.Title // already escaped by the parser
	if title == "" {
		title = vkmarkup.EscapeKeepLinks(a.Title)
	}

	blocks := []string{"# 📰 " + title}
	var files []File
	for i, b := range art.Blocks {
		switch b.Kind {
		case article.Paragraph:
			blocks = append(blocks, b.Text)
		case article.ListItem:
			item := "• " + b.Text
			if i > 0 && art.Blocks[i-1].Kind == article.ListItem {
				blocks[len(blocks)-1] += "\n" + item // no gaps inside a list
				continue
			}
			blocks = append(blocks, item)
		case article.Heading:
			blocks = append(blocks, strings.Repeat("#", b.Level)+" "+b.Text)
		case article.Image:
			if b.Lost() {
				blocks = append(blocks, strings.TrimSpace(`\[deleted photo\] `+b.Text))
				continue
			}
			id := idPrefix + strings.TrimSuffix(b.Src, filepath.Ext(b.Src))
			if !mediaIDRe.MatchString(id) {
				return block{}, fmt.Errorf("article %s: image %q: bad media id", a.File, b.Src)
			}
			files = append(files, File{Path: filepath.Join(dir, b.Src), Type: MediaPhoto, ID: id})
			link := "![](tg://photo?id=" + id + ")"
			if b.Text != "" {
				link = "![](tg://photo?id=" + id + ` "` + b.Text + `")`
			}
			blocks = append(blocks, link)
		}
	}
	return block{text: strings.Join(blocks, "\n\n"), files: files}, nil
}

// joinBlocks joins two markdown parts with a blank line, skipping empty ones.
func joinBlocks(a, b string) string {
	if a == "" || b == "" {
		return a + b
	}
	return a + "\n\n" + b
}

// hardBreaks turns single newlines into markdown hard line breaks ("\" + newline)
// and blank lines between paragraphs of text into visible empty lines. Around
// headings, media and other blocks blank lines stay as they are: those have
// their own gaps, and rich messages accept media only as a separate block.
func hardBreaks(s string) string {
	lines := strings.Split(s, "\n")
	// VK texts often separate paragraphs with " \n \n": a space-only line must
	// count as blank, and trailing spaces mean nothing (two of them would even
	// be a markdown hard break of their own)
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t")
	}
	var b strings.Builder
	last := "" // the last line that is not blank
	for i, l := range lines {
		if l != "" {
			if i > 0 && lines[i-1] == "" && isText(last) && isText(l) {
				b.WriteString(emptyLine)
			}
			last = l
		}
		b.WriteString(l)
		if i == len(lines)-1 {
			break
		}
		if l != "" && lines[i+1] != "" && !isMediaLink(l) && !isMediaLink(lines[i+1]) {
			b.WriteString(`\`)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// isText tells a line of a text paragraph from the markup we put around it: a
// heading, a rule, media or HTML. Text cannot look like them, as it is escaped;
// only an autolink also starts with "<".
func isText(line string) bool {
	if strings.HasPrefix(line, "<http://") || strings.HasPrefix(line, "<https://") {
		return true
	}
	return line != "" && line != "---" && !isMediaLink(line) &&
		!strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "<")
}

func isMediaLink(line string) bool {
	return strings.HasPrefix(line, "![](tg://")
}

// htmlQuote renders text as a rich message <blockquote>. Markdown is not parsed
// inside HTML blocks, so line breaks become <br> instead of "\" and the text is
// HTML-escaped instead of markdown-escaped. The result is a single line, so
// hardBreaks leaves it alone. No text, no quote.
func htmlQuote(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	text = strings.ReplaceAll(html.EscapeString(text), "\n", "<br>")
	return "<blockquote>" + text + "</blockquote>"
}
