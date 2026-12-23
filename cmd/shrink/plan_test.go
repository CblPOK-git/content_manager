package main

import (
	"maps"
	"slices"
	"testing"

	"github.com/cblpok-git/content_manager/internal/render"
)

func TestPlan(t *testing.T) {
	const mb = 1_000_000
	video := func(name string, size int64) file { return file{name, render.MediaVideo, size * mb} }
	photo := func(name string, size int64) file { return file{name, render.MediaPhoto, size * mb} }
	tests := []struct {
		name     string
		messages [][]file
		want     map[string]int64 // in MB
		tooBig   []int
	}{
		{"fits", [][]file{{video("a", 30), photo("p", 18)}}, nil, nil},
		{"one big", [][]file{{video("a", 100)}}, map[string]int64{"a": 48}, nil},
		{"photos take their part", [][]file{{photo("p", 8), video("a", 100)}}, map[string]int64{"a": 40}, nil},
		{"small ones stay", [][]file{{video("a", 100), video("b", 8), video("c", 90)}}, map[string]int64{"a": 20, "c": 20}, nil},
		{"audio too", [][]file{{{"a", render.MediaAudio, 70 * mb}}}, map[string]int64{"a": 48}, nil},
		{"in two messages: the smaller size", [][]file{{video("a", 100)}, {video("a", 100), photo("p", 18)}}, map[string]int64{"a": 30}, nil},
		{"only photos", [][]file{{video("a", 100)}, {photo("p", 60)}}, map[string]int64{"a": 48}, []int{1}},
		{"no room for the video", [][]file{{photo("p", 48), video("a", 9)}}, nil, []int{0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, tooBig := plan(tt.messages, 48*mb)
			want := map[string]int64{}
			for name, size := range tt.want {
				want[name] = size * mb
			}
			if !maps.Equal(got, want) || !slices.Equal(tooBig, tt.tooBig) {
				t.Errorf("plan = %v, too big %v; want %v, %v", got, tooBig, want, tt.tooBig)
			}
		})
	}
}

func TestChooseEncoding(t *testing.T) {
	for _, tt := range []struct {
		seconds float64
		height  int
	}{{60, 720}, {600, 480}, {1500, 360}, {3600, 240}, {6100, 240}, {20000, 240}} {
		e := chooseEncoding(48_000_000, tt.seconds)
		if e.height != tt.height {
			t.Errorf("%.0f s: height %d, want %d", tt.seconds, e.height, tt.height)
		}
		if bytes := float64(e.videoKbps+e.audioKbps) * 1000 / 8 * tt.seconds; bytes > 48_000_000 {
			t.Errorf("%.0f s: %.0f bytes, over the size", tt.seconds, bytes)
		}
	}
}
