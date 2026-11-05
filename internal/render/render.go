package render

import (
	"fmt"
	"strings"
	"time"

	"github.com/cblpok-git/content_manager/internal/content"
)

func Caption(p content.Post, text string, loc *time.Location) string {
	var parts []string
	t := time.Unix(p.Date, 0).In(loc)
	parts = append(parts, t.Format("2006-01-02 15:04"))
	parts = append(parts, "❤️ "+fmt.Sprintf("%d", p.Likes))
	parts = append(parts, "📢 "+fmt.Sprintf("%d", p.Reposts))
	parts = append(parts, "💬 "+fmt.Sprintf("%d", p.Comments))
	if p.Views != nil {
		parts = append(parts, "👁 "+fmt.Sprintf("%d", *p.Views))
	}

	bottomStr := strings.Join(parts, " · ")

	return text + "\n\n" + bottomStr

}
