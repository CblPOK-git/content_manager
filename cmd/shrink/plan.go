package main

import (
	"slices"

	"github.com/cblpok-git/content_manager/internal/render"
)

// file is a file of a message; only video and audio can be made smaller.
type file struct {
	path string
	kind render.MediaType
	size int64
}

func (f file) shrinkable() bool {
	return f.kind == render.MediaVideo || f.kind == render.MediaAudio
}

// plan picks the files to shrink and their new sizes, so that every message
// fits into budget. The biggest files of a message are cut to one common size
// and the smaller ones stay as they are. A file may be in several messages:
// the smallest size wins. tooBig are the messages that cannot fit this way.
func plan(messages [][]file, budget int64) (targets map[string]int64, tooBig []int) {
	targets = map[string]int64{}
	for i, files := range messages {
		var media []file
		left, total := budget, int64(0)
		for _, f := range files {
			total += f.size
			if f.shrinkable() {
				media = append(media, f)
			} else {
				left -= f.size
			}
		}
		if total <= budget {
			continue
		}
		slices.SortFunc(media, func(a, b file) int { return int(a.size - b.size) })

		// from the smallest: a file under its equal share leaves the rest to others
		for j, f := range media {
			share := left / int64(len(media)-j)
			if f.size <= share {
				left -= f.size
				continue
			}
			if share < minSize {
				tooBig = append(tooBig, i)
				break
			}
			for _, big := range media[j:] {
				if old, ok := targets[big.path]; !ok || share < old {
					targets[big.path] = share
				}
			}
			left = 0
			break
		}
		if left < 0 && len(media) == 0 {
			tooBig = append(tooBig, i)
		}
	}
	return targets, tooBig
}

// minSize is where shrinking stops making sense.
const minSize = 1_000_000

// encoding is what fits seconds of video into size bytes.
type encoding struct {
	videoKbps, audioKbps int
	height               int  // frames higher than this are scaled down
	low                  bool // hours of video: fewer frames, mono
}

// chooseEncoding leaves a margin: the encoder does not hit the size exactly.
// The fewer bits there are, the smaller the frame, or it falls into blocks.
func chooseEncoding(size int64, seconds float64) encoding {
	total := int(float64(size) * 8 / seconds / 1000 * 0.93)
	e := encoding{audioKbps: 96, height: 720}
	switch {
	case total < 200:
		e.audioKbps, e.low = min(24, total/2), true
	case total < 500:
		e.audioKbps = 48
	}
	e.videoKbps = total - e.audioKbps
	switch {
	case e.low:
		e.height = 240
	case e.videoKbps < 300:
		e.height = 360
	case e.videoKbps < 900:
		e.height = 480
	}
	return e
}
