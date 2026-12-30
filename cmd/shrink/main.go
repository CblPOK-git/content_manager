// Command shrink re-encodes the videos and audios of the export that make a
// message too big for a Telegram bot. It replaces the files in the export, so
// run it on a copy that can be exported again. It needs ffmpeg and ffprobe.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/cblpok-git/content_manager/internal/content"
	"github.com/cblpok-git/content_manager/internal/mp4"
	"github.com/cblpok-git/content_manager/internal/render"
)

// budget is a little under the limit: the request has more than the files.
const budget = render.MaxUploadBytes - 2_000_000

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(logger); err != nil {
		logger.Error("shrink failed", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	root := flag.String("content", content.DefaultRoot, "path to the export directory")
	dryRun := flag.Bool("dry-run", false, "only list the files")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	messages, names, err := loadMessages(*root)
	if err != nil {
		return err
	}
	targets, tooBig := plan(messages, budget)
	for _, i := range tooBig {
		logger.Error("cannot fit", "message", names[i])
	}

	failed := len(tooBig)
	for _, path := range slices.Sorted(maps.Keys(targets)) {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		fmt.Printf("%s: %d MB -> %d MB\n", path, info.Size()/1_000_000, targets[path]/1_000_000)
		if *dryRun {
			continue
		}
		if err := shrink(ctx, path, targets[path]); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			failed++
			logger.Error("file left as it was", "path", path, "err", err)
		}
	}
	fmt.Printf("files: %d, failed: %d\n", len(targets), failed)
	if failed > 0 {
		return fmt.Errorf("%d not done", failed)
	}
	return nil
}

// loadMessages renders the export and returns the files of every message.
func loadMessages(root string) (messages [][]file, names []string, err error) {
	export, err := content.Load(root)
	if err != nil {
		return nil, nil, err
	}
	renderer := render.NewRenderer(export, time.UTC)

	add := func(name string, m render.Message) error {
		var files []file
		for _, f := range m.Files {
			info, err := os.Stat(f.Path)
			if err != nil {
				return err
			}
			files = append(files, file{path: f.Path, kind: f.Type, size: info.Size()})
		}
		messages, names = append(messages, files), append(names, name)
		return nil
	}
	for _, p := range export.Posts {
		if p.IsAd {
			continue
		}
		// Plan and not Prepare: that one refuses the messages we are here for
		text, repostTexts, err := content.ReadTexts(root, p)
		if err != nil {
			return nil, nil, err
		}
		m, err := renderer.PlanPost(p, text, repostTexts)
		if err != nil {
			return nil, nil, err
		}
		if err := add(fmt.Sprintf("post %d", p.ID), m); err != nil {
			return nil, nil, err
		}
		for _, c := range export.Comments[p.ID] {
			m, err := renderer.PlanComment(c, p.ID)
			if err != nil {
				return nil, nil, err
			}
			if err := add(fmt.Sprintf("post %d comment %d", p.ID, c.ID), m); err != nil {
				return nil, nil, err
			}
		}
	}
	return messages, names, nil
}

// shrink re-encodes the file to at most size bytes and replaces it. The
// original stays until the new file is checked.
func shrink(ctx context.Context, path string, size int64) error {
	if filepath.Ext(path) == ".mp4" {
		if err := mp4.CheckComplete(path); err != nil {
			return err
		}
	}
	seconds, err := duration(ctx, path)
	if err != nil {
		return err
	}
	ext := filepath.Ext(path)
	tmp := strings.TrimSuffix(path, ext) + ".shrink" + ext
	defer os.Remove(tmp) // gone already when all is well

	// long videos may come out over the size: aim lower by as much and try again
	aim := size
	for attempt := 1; ; attempt++ {
		if err := encode(ctx, path, tmp, aim, seconds); err != nil {
			return err
		}
		info, err := os.Stat(tmp)
		if err != nil {
			return err
		}
		if info.Size() <= size {
			break
		}
		if attempt == 3 {
			return fmt.Errorf("came out as %d bytes, want at most %d", info.Size(), size)
		}
		aim = int64(float64(aim) * float64(size) / float64(info.Size()) * 0.95)
	}
	got, err := duration(ctx, tmp)
	if err != nil {
		return err
	}
	if math.Abs(got-seconds) > 2 {
		return fmt.Errorf("came out %.0f s long, was %.0f s", got, seconds)
	}
	return os.Rename(tmp, path)
}

// duration returns the length of a video or an audio in seconds.
func duration(ctx context.Context, path string) (float64, error) {
	out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error",
		"-show_entries", "format=duration", "-of", "csv=p=0", path).Output()
	if err != nil {
		return 0, fmt.Errorf("ffprobe: %w", err)
	}
	seconds, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil || seconds <= 0 {
		return 0, fmt.Errorf("ffprobe: bad duration %q", out)
	}
	return seconds, nil
}

func encode(ctx context.Context, from, to string, size int64, seconds float64) error {
	e := chooseEncoding(size, seconds)
	args := []string{"-v", "error", "-nostdin", "-y", "-i", from}
	if filepath.Ext(from) == ".mp3" {
		args = append(args, "-vn", "-c:a", "libmp3lame", "-b:a", fmt.Sprintf("%dk", min(e.videoKbps+e.audioKbps, 192)))
	} else {
		rate := fmt.Sprintf("%dk", e.videoKbps)
		filter := fmt.Sprintf("scale=-2:'min(%d,trunc(ih/2)*2)'", e.height)
		if e.low {
			filter += ",fps=12"
			args = append(args, "-ac", "1", "-ar", "22050")
		}
		args = append(args,
			"-map", "0:v:0", "-map", "0:a:0?",
			"-vf", filter,
			"-c:v", "libx264", "-preset", "medium", "-pix_fmt", "yuv420p",
			"-b:v", rate, "-maxrate", rate, "-bufsize", fmt.Sprintf("%dk", 2*e.videoKbps),
			"-c:a", "aac", "-b:a", fmt.Sprintf("%dk", e.audioKbps),
			"-movflags", "+faststart")
	}
	out, err := exec.CommandContext(ctx, "ffmpeg", append(args, to)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg: %w: %s", err, out)
	}
	return nil
}
