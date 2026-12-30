package render

import (
	"fmt"
	"os"
	"path/filepath"
	"unicode/utf8"

	"github.com/cblpok-git/content_manager/internal/mp4"
)

// Telegram's limits for one message.
const (
	// The documentation gives 50 MB per file, but the whole request is limited
	// too: 8 files of 67 MB together, 18 the biggest, got 413.
	MaxUploadBytes = 50_000_000
	maxRichRunes   = 32768
	maxRichMedia   = 50
)

// checkLimits finds out before sending what Telegram would refuse, or show
// broken: a video that was not copied to the end. A missing file of a linked
// post is found here too.
func checkLimits(m Message) error {
	var total int64
	for _, f := range m.Files {
		info, err := os.Stat(f.Path)
		if err != nil {
			return fmt.Errorf("missing file: %w", err)
		}
		total += info.Size()
		if filepath.Ext(f.Path) == ".mp4" {
			if err := mp4.CheckComplete(f.Path); err != nil {
				return err
			}
		}
	}
	if total > MaxUploadBytes {
		return fmt.Errorf("files take %d MB, a bot can send %d: run cmd/shrink", total/1_000_000, MaxUploadBytes/1_000_000)
	}
	if m.Kind != KindRich {
		return nil
	}
	if n := utf8.RuneCountInString(m.Text); n > maxRichRunes {
		return fmt.Errorf("text has %d characters, the limit is %d", n, maxRichRunes)
	}
	if len(m.Files) > maxRichMedia {
		return fmt.Errorf("%d media, the limit is %d", len(m.Files), maxRichMedia)
	}
	return nil
}

// fitsIntoOrdinaryMessage reports whether text is within the bot limit for this kind of message.
// HTML tags count too, though Telegram does not count them: close enough.
func fitsIntoOrdinaryMessage(kind Kind, text string) bool {
	limit := 1024 // caption limit for any media message
	if kind == KindText {
		limit = 4096
	}
	return utf8.RuneCountInString(text) <= limit
}
