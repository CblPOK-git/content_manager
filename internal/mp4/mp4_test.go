package mp4

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func u32(ns ...uint32) []byte {
	var b []byte
	for _, n := range ns {
		b = binary.BigEndian.AppendUint32(b, n)
	}
	return b
}

func mkBox(kind string, body ...[]byte) []byte {
	b := slices.Concat(body...)
	return slices.Concat(u32(uint32(len(b)+8)), []byte(kind), b)
}

var (
	straight = []uint32{0x10000, 0, 0, 0, 0x10000, 0, 0, 0, 0x40000000}
	turned   = []uint32{0, 0x10000, 0, 0xffff0000, 0, 0, 0, 0, 0x40000000}
)

func trak(matrix []uint32, w, h uint32) []byte {
	return mkBox("trak", mkBox("tkhd", make([]byte, 40), u32(matrix...), u32(w<<16, h<<16)))
}

func TestRead(t *testing.T) {
	mvhd := mkBox("mvhd", u32(0, 0, 0, 1000, 61_500), make([]byte, 80))
	mvhd64 := mkBox("mvhd", u32(1<<24, 0, 0, 0, 0, 1000, 0, 61_500), make([]byte, 80))
	sound := trak(straight, 0, 0)
	video := trak(straight, 1280, 720)
	mdat := mkBox("mdat", make([]byte, 100))
	// the same mdat with a 64-bit size
	longMdat := slices.Concat(u32(1), []byte("mdat"), u32(0, 116), make([]byte, 100))

	tests := []struct {
		name string
		file []byte
		want Info
	}{
		{"header first", slices.Concat(mkBox("moov", mvhd, video), mdat), Info{1280, 720, 61}},
		{"header last, sound before video", slices.Concat(mdat, mkBox("moov", mvhd, sound, video)), Info{1280, 720, 61}},
		{"64-bit sizes", slices.Concat(longMdat, mkBox("moov", mvhd64, video)), Info{1280, 720, 61}},
		{"turned by 90 degrees", mkBox("moov", mvhd, trak(turned, 1280, 720)), Info{720, 1280, 61}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Read(bytes.NewReader(tt.file))
			if err != nil || got != tt.want {
				t.Errorf("Read = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestReadErrors(t *testing.T) {
	good := mkBox("moov", trak(straight, 1280, 720))
	tests := map[string][]byte{
		"empty":         nil,
		"not mp4":       []byte("just some text, long enough"),
		"cut":           good[:len(good)-10],
		"only sound":    mkBox("moov", trak(straight, 0, 0)),
		"zero-size box": slices.Concat(u32(1), []byte("moov"), u32(0, 0)),
		"short tkhd":    mkBox("moov", mkBox("trak", mkBox("tkhd"))),
	}
	for name, file := range tests {
		t.Run(name, func(t *testing.T) {
			if got, err := Read(bytes.NewReader(file)); err == nil {
				t.Errorf("Read = %+v, want an error", got)
			}
		})
	}
}

func TestCheckComplete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "video.mp4")
	whole := slices.Concat(mkBox("moov", trak(straight, 1280, 720)), mkBox("mdat", make([]byte, 100)))
	for cut, want := range map[int]string{0: "", 1: "cut short", 90: "cut short"} {
		if err := os.WriteFile(path, whole[:len(whole)-cut], 0o644); err != nil {
			t.Fatal(err)
		}
		err := CheckComplete(path)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%d bytes cut: err = %v, want %q in it", cut, err, want)
		}
	}
}
