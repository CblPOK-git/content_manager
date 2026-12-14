package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/cblpok-git/content_manager/internal/content"
	"github.com/cblpok-git/content_manager/internal/render"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(); err != nil {
		logger.Error("dry run failed", "err", err)
		os.Exit(1)
	}
}

func run() error {
	root := flag.String("content", content.DefaultRoot, "path to the export directory")
	flag.Parse()

	posts, err := content.LoadPosts(*root)
	if err != nil {
		return fmt.Errorf("content load: %w", err)
	}

	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		return fmt.Errorf("time load location: %w", err)
	}

	kinds := map[render.Kind]int{} // posts amount per kind
	reasons := map[string]int{}    // failures per reason
	examples := map[string]int64{} // first post id per reason
	ads := 0

	fail := func(reason string, id int64) {
		reasons[reason]++
		if _, ok := examples[reason]; !ok {
			examples[reason] = id
		}
	}

	for _, p := range posts {
		if p.IsAd {
			ads++
			examples["ads"] = p.ID
			continue
		}
		text, repost, err := content.ReadTexts(*root, p)
		if err != nil {
			fail(err.Error(), p.ID)
			continue
		}
		msg, err := render.PlanPost(*root, p, text, repost, loc)
		if err != nil {
			_, reason, found := strings.Cut(err.Error(), ": ")
			if found {
				fail(reason, p.ID)
			} else {
				fail(err.Error(), p.ID)
			}
		} else {
			kinds[msg.Kind]++
		}
	}
	fmt.Printf("kinds: %+v\n", kinds)
	fmt.Printf("error reasons: %+v\n", reasons)
	fmt.Printf("examples: %+v\n", examples)
	fmt.Printf("ads: %d\n", ads)

	return nil

}
