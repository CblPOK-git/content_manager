package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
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

	export, err := content.Load(*root)
	if err != nil {
		return fmt.Errorf("load export: %w", err)
	}

	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		return fmt.Errorf("time load location: %w", err)
	}

	renderer := render.NewRenderer(export, loc)

	postKinds, commentKinds := map[render.Kind]int{}, map[render.Kind]int{}
	ads, failed := 0, 0
	for _, p := range export.Posts {
		if p.IsAd {
			ads++
			continue
		}
		msg, err := renderer.PreparePost(p)
		if err != nil {
			failed++
			fmt.Println(err)
		} else {
			postKinds[msg.Kind]++
		}
		// one by one, to see every broken comment and not only the first
		for _, c := range content.ThreadOrder(content.RestoreDeleted(export.Comments[p.ID])) {
			msgs, err := renderer.PrepareComments([]content.Comment{c}, p.ID)
			if err != nil {
				failed++
				fmt.Printf("post %d: %v\n", p.ID, err)
				continue
			}
			commentKinds[msgs[0].Kind]++
		}
	}
	fmt.Printf("posts: %+v, ads skipped: %d\n", postKinds, ads)
	fmt.Printf("comments: %+v\n", commentKinds)
	fmt.Printf("failed: %d\n", failed)
	if failed > 0 {
		return fmt.Errorf("%d messages cannot be sent", failed)
	}
	return nil
}
