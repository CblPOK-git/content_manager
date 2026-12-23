// Package article parses a VK article export (article_N.html: only the article
// body, images next to it as article_N_img_K.jpg) into blocks of rich markdown.
package article

import (
	"fmt"
	"io"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/net/html"

	"github.com/cblpok-git/content_manager/internal/vkmarkup"
)

type Kind int

const (
	Paragraph Kind = iota
	ListItem
	Heading
	Image
)

// Block is one top-level piece of the article.
type Block struct {
	Kind  Kind
	Level int    // heading level: 2 for <h2>, 3 for <h3>...
	Text  string // rich markdown: paragraph, list item or heading text, image caption
	Src   string // image file name, relative to the article
}

// Lost reports an image that VK did not give to the export: only its mark is there.
func (b Block) Lost() bool {
	return strings.HasSuffix(strings.TrimSuffix(b.Src, path.Ext(b.Src)), "_img_missing")
}

type Article struct {
	Title  string // the first <h1>
	Blocks []Block
}

var spaceRe = regexp.MustCompile(`\s+`)

// inline is an open inline element (strong, em, a): where its text starts
// in the buffer and what to wrap it in when it closes.
type inline struct {
	start int
	tag   string
	href  string
}

type parser struct {
	a       Article
	buf     string // text of the current block, already markdown
	kind    Kind
	level   int
	inBlock bool
	caption bool // inside <figcaption>: the text goes to the last image
	open    []inline
	skip    int // depth inside <svg>: icons, no text
}

// Parse reads the article html. Unknown tags are transparent: their text
// goes to the enclosing block, text outside any block is dropped.
func Parse(r io.Reader) (Article, error) {
	var p parser
	z := html.NewTokenizer(r)
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			if z.Err() == io.EOF {
				p.flush()
				return p.a, nil
			}
			return Article{}, fmt.Errorf("parse article: %w", z.Err())
		case html.TextToken:
			if p.skip == 0 && (p.inBlock || p.caption) {
				p.buf += p.escape(spaceRe.ReplaceAllString(string(z.Text()), " "))
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			tok := z.Token()
			if tok.Data == "svg" && tt == html.StartTagToken {
				p.skip++
			}
			if p.skip > 0 {
				continue
			}
			if err := p.start(tok); err != nil {
				return Article{}, err
			}
		case html.EndTagToken:
			tok := z.Token()
			if tok.Data == "svg" {
				p.skip--
				continue
			}
			if p.skip > 0 {
				continue
			}
			p.end(tok.Data)
		}
	}
}

func (p *parser) start(tok html.Token) error {
	switch tok.Data {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		p.begin(Heading)
		p.level = int(tok.Data[1] - '0')
	case "p", "blockquote":
		p.begin(Paragraph)
	case "li":
		p.begin(ListItem)
	case "br":
		p.buf += "\n"
	case "strong", "b", "em", "i":
		p.open = append(p.open, inline{start: len(p.buf), tag: tok.Data})
	case "a":
		p.open = append(p.open, inline{start: len(p.buf), tag: "a", href: attr(tok, "href")})
	case "img":
		src := attr(tok, "src")
		if src == "" || filepath.Base(src) != src {
			return fmt.Errorf("article image %q: want a file name next to the article", src)
		}
		// an image ends the current paragraph, the text after it starts a new one
		kind, wasInBlock := p.kind, p.inBlock
		p.flush()
		p.a.Blocks = append(p.a.Blocks, Block{Kind: Image, Src: src})
		if wasInBlock {
			p.begin(kind)
		}
	case "figcaption":
		p.flush()
		p.caption = true
	}
	return nil
}

func (p *parser) end(tag string) {
	switch tag {
	case "h1", "h2", "h3", "h4", "h5", "h6", "p", "li", "blockquote":
		p.flush()
	case "strong", "b", "em", "i", "a":
		p.closeInline(tag)
	case "figcaption":
		text := cleanLines(p.buf)
		p.buf, p.caption = "", false
		if n := len(p.a.Blocks); n > 0 && p.a.Blocks[n-1].Kind == Image {
			p.a.Blocks[n-1].Text = text
		}
	}
}

// escape makes text literal markdown. Bare addresses become autolinks, except
// where a link is not allowed: inside <a> (no link in a link) and in an image
// caption (it goes to the media title, which is not parsed).
func (p *parser) escape(s string) string {
	if p.caption {
		return vkmarkup.Escape(s)
	}
	for _, in := range p.open {
		if in.tag == "a" {
			return vkmarkup.Escape(s)
		}
	}
	return vkmarkup.EscapeKeepLinks(s)
}

// begin starts a new block, closing the previous one if a tag was left open.
func (p *parser) begin(k Kind) {
	p.flush()
	p.kind, p.level, p.inBlock = k, 0, true
}

// flush finishes the current block; empty blocks are dropped.
func (p *parser) flush() {
	if !p.inBlock {
		return
	}
	text := cleanLines(p.buf)
	p.buf, p.inBlock, p.open = "", false, nil
	if text == "" {
		return
	}
	if p.kind == Heading && p.level == 1 && p.a.Title == "" {
		p.a.Title = text
		return
	}
	p.a.Blocks = append(p.a.Blocks, Block{Kind: p.kind, Level: p.level, Text: text})
}

// closeInline wraps the text written since the matching open tag. Spaces stay
// outside the markers: "** bold **" is not bold in markdown.
func (p *parser) closeInline(tag string) {
	i := len(p.open) - 1
	if i < 0 || p.open[i].tag != tag {
		return // stray closing tag
	}
	in := p.open[i]
	p.open = p.open[:i]
	if in.start > len(p.buf) {
		return // the block was flushed in between
	}

	inner := p.buf[in.start:]
	trimmed := strings.TrimSpace(inner)
	if trimmed == "" {
		return
	}
	lead := inner[:strings.Index(inner, trimmed)]
	trail := inner[len(lead)+len(trimmed):]

	var wrapped string
	switch tag {
	case "strong", "b":
		wrapped = "**" + trimmed + "**"
	case "em", "i":
		wrapped = "*" + trimmed + "*"
	case "a":
		wrapped = link(trimmed, in.href)
	}
	p.buf = p.buf[:in.start] + lead + wrapped + trail
}

// link renders a clickable title; relative VK links get the VK host.
func link(text, href string) string {
	if href == "" {
		return text
	}
	if strings.HasPrefix(href, "/") {
		href = "https://vk.com" + href
	}
	href = strings.NewReplacer("(", "%28", ")", "%29", " ", "%20").Replace(href)
	return "[" + text + "](" + href + ")"
}

// cleanLines trims every line and drops empty ones: html whitespace means nothing,
// only <br> makes a line break.
func cleanLines(s string) string {
	var lines []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n")
}

func attr(tok html.Token, name string) string {
	for _, a := range tok.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}
