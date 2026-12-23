package vkmarkup

import (
	"slices"
	"testing"
)

func TestRefs(t *testing.T) {
	post := func(key string) Ref { return Ref{Key: key} }
	photo := func(key string) Ref { return Ref{Photo: true, Key: key} }
	tests := []struct {
		name string
		in   string
		want []Ref
	}{
		{"nothing", "просто текст", nil},
		{"post", "пруф https://vk.com/wall-1_20.", []Ref{post("-1_20")}},
		{"no scheme", "vk.com/wall-1_20", []Ref{post("-1_20")}},
		{"post of a person", "https://vk.com/wall5_20", []Ref{post("5_20")}},
		{"other hosts", "m.vk.com/wall-1_2 vk.ru/wall-1_3 http://vkontakte.ru/wall-1_4", []Ref{post("-1_2"), post("-1_3"), post("-1_4")}},
		{"opened over a page", "https://vk.com/some_group?w=wall-1_20%2Fall", []Ref{post("-1_20")}},
		{"link to a reply", "https://vk.com/wall-1_20?reply=30&thread=25", []Ref{post("-1_20")}},
		{"photo", "https://vk.com/photo-1_20", []Ref{photo("-1_20")}},
		{"photo opened over a page", "https://vk.com/some_group?z=photo-1_20%2Falbum-1_00%2Frev", []Ref{photo("-1_20")}},
		{"photo of a post", "https://vk.com/feed?z=photo-1_20%2Fwall-1_30", []Ref{photo("-1_20")}},
		{"in order, with repeats", "vk.com/wall-1_2, vk.com/photo-1_3 vk.com/wall-1_2", []Ref{post("-1_2"), photo("-1_3"), post("-1_2")}},
		{"profile, album and video are not posts", "vk.com/id5 vk.com/album-1_2 vk.com/video-1_2", nil},
		{"other site", "https://notvk.com/wall-1_2 https://e.com/wall-1_2", nil},
		{"no address", "wall-1_2", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Refs(tt.in); !slices.Equal(got, tt.want) {
				t.Errorf("Refs(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}
