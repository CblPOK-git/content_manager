// Package vkmarkup converts VK wiki markup found in post texts.
package vkmarkup

import (
	"regexp"
	"strings"
)

// markupRe matches any [head|rest] block: head has no '|', neither part has brackets.
var markupRe = regexp.MustCompile(`\[([^\[\]|]+)\|([^\[\]]*)\]`)

// mentionRe matches the head of a group or user mention: club123, public123, id123.
var mentionRe = regexp.MustCompile(`^(club|public|id)\d+$`)

// style tells convert how to output plain text pieces and links.
type style struct {
	text func(s string) string
	link func(text, url string) string
}

// ToPlain converts VK wiki markup to plain text:
//
//	[#blur|word|replacement] -> word
//	[#alias|text|url]        -> text url (just url when text is the url itself)
//	[clubN|Name], [idN|Name] -> Name (links to VK make no sense outside VK)
//	[address|text]           -> text address
//
// Anything else in square brackets is left untouched.
func ToPlain(s string) string {
	return convert(s, style{
		text: func(s string) string { return s },
		link: textAndURL,
	})
}

// ToRich converts VK wiki markup to rich message markdown: links become
// clickable titles [text](url), everything else is converted as in ToPlain
// and escaped, so the result can go into a rich message as is.
func ToRich(s string) string {
	return convert(s, style{
		text: EscapeKeepLinks,
		link: markdownLink,
	})
}

// convert walks the text, passing markup through replace and the text
// between markup blocks through st.text.
func convert(s string, st style) string {
	var b strings.Builder
	last := 0
	for _, m := range markupRe.FindAllStringSubmatchIndex(s, -1) {
		// m holds index pairs: whole match, group 1 (head), group 2 (rest)
		b.WriteString(st.text(s[last:m[0]]))
		b.WriteString(replace(s[m[0]:m[1]], s[m[2]:m[3]], s[m[4]:m[5]], st))
		last = m[1]
	}
	b.WriteString(st.text(s[last:]))
	return b.String()
}

func replace(whole, head, rest string, st style) string {
	switch {
	case head == "#blur":
		word, _, _ := strings.Cut(rest, "|")
		return st.text(word)
	case head == "#alias":
		i := strings.LastIndex(rest, "|")
		if i < 0 {
			return st.text(whole)
		}
		return st.link(rest[:i], rest[i+1:])
	case mentionRe.MatchString(head):
		return st.text(rest)
	case looksLikeAddress(head):
		return st.link(rest, head)
	default:
		return st.text(whole)
	}
}

// textAndURL renders a link as "text url", or only the url when the text
// repeats it (VK often shows the address itself as the link text).
func textAndURL(text, url string) string {
	if text == "" || sameAddress(text, url) {
		return url
	}
	return text + " " + url
}

// markdownLink renders a clickable title. The text is escaped, the url is not:
// markdown would keep the backslashes in the address.
func markdownLink(text, url string) string {
	if text == "" {
		text = url
	}
	text = Escape(text) // no autolinks: a link inside link text is not allowed
	if !strings.Contains(url, "://") {
		url = "https://" + url
	}
	url = strings.NewReplacer("(", "%28", ")", "%29", " ", "%20").Replace(url)
	return "[" + text + "](" + url + ")"
}

// sameAddress compares addresses ignoring the scheme and a trailing slash.
// VK cuts long link texts with an ellipsis, so "vk.com/app10..." matches
// any address starting with vk.com/app10.
func sameAddress(text, url string) bool {
	text, url = trimAddress(text), trimAddress(url)
	for _, ellipsis := range []string{"...", "…"} {
		if prefix, ok := strings.CutSuffix(text, ellipsis); ok {
			return prefix != "" && strings.HasPrefix(url, prefix)
		}
	}
	return text == url
}

func trimAddress(s string) string {
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	return strings.TrimSuffix(s, "/")
}

// looksLikeAddress tells a link target from arbitrary bracketed text like [1|2].
func looksLikeAddress(s string) bool {
	return strings.Contains(s, ".") && !strings.ContainsAny(s, " \t\n")
}

// special lists the characters that markdown can take for markup. CommonMark
// lets any ASCII punctuation be escaped, but Telegram keeps the backslash
// before the others: "\?" shows as "\?" (seen for ? " , : / % ;).
const special = "\\`*_[]()<>#+-.!|~=$&"

// Escape makes s literal text for rich message markdown by putting a backslash
// before every character in special: *emphasis*, ~~strike~~, ||spoiler||,
// `code`, $math$, <html>, &entities;, [links], and line starts like "1.",
// "-", "#", ">". Use it where a link is not allowed, e.g. inside link text.
func Escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 128 && strings.ContainsRune(special, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// urlRe finds bare addresses in text.
var urlRe = regexp.MustCompile(`https?://[^\s<>]+`)

// EscapeKeepLinks escapes text like Escape, but keeps bare addresses clickable:
// escaping would break them, so they become autolinks <https://...>, which
// markdown does not parse inside.
func EscapeKeepLinks(s string) string {
	var b strings.Builder
	last := 0
	for _, m := range urlRe.FindAllStringIndex(s, -1) {
		url := trimURL(s[m[0]:m[1]])
		if strings.HasSuffix(url, "://") {
			continue // nothing after the scheme: plain text
		}
		b.WriteString(Escape(s[last:m[0]]))
		b.WriteByte('<')
		b.WriteString(url)
		b.WriteByte('>')
		last = m[0] + len(url)
	}
	b.WriteString(Escape(s[last:]))
	return b.String()
}

// trimURL drops sentence punctuation stuck to the end of an address,
// like the dot in "see https://e.com." or the paren in "(https://e.com)".
// A closing paren stays when it closes one inside the address: wiki/a_(b).
func trimURL(url string) string {
	for {
		trimmed := strings.TrimRight(url, ".,:;!?'\"")
		if strings.HasSuffix(trimmed, ")") && strings.Count(trimmed, "(") < strings.Count(trimmed, ")") {
			trimmed = trimmed[:len(trimmed)-1]
		}
		if trimmed == url {
			return url
		}
		url = trimmed
	}
}
