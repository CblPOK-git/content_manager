// Package vkmarkup converts VK wiki markup found in post texts.
package vkmarkup

import (
	"regexp"
	"strings"
)

var blurRe = regexp.MustCompile(`\[#blur\|([^|\]]*)\|[^\]]*\]`)

// StripBlur replaces VK auto-censorship [#blur|word|replacement] with the word itself.
func StripBlur(s string) string {
	s = blurRe.ReplaceAllString(s, "$1")
	return s
}

// StripMarkdown replaces VK auto-censorship [#blur|word|replacement] with the word itself.
func StripMarkdown(s string) string {
	s = strings.ReplaceAll(s, "*", "\\*")
	s = strings.ReplaceAll(s, "_", "\\_")
	return s
}
