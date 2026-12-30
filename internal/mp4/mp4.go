// Package mp4 reads the frame size and the length of a video from its header and
// tells a file that was not copied to the end.
package mp4

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

// Info is what a player needs to know before it has the whole file.
type Info struct {
	Width, Height int // as shown: rotation is applied
	Seconds       int
}

// box is a piece of an mp4 file: a type and a body, which may be other boxes.
type box struct {
	kind       string
	start, end int64 // of the body
}

// Read finds the first video track of the file. It moves the position of r.
func Read(r io.ReadSeeker) (Info, error) {
	size, err := r.Seek(0, io.SeekEnd)
	if err != nil {
		return Info{}, err
	}
	top, err := boxes(r, 0, size)
	if err != nil {
		return Info{}, err
	}
	moov, ok := find(top, "moov")
	if !ok {
		return Info{}, errors.New("mp4: no moov box")
	}
	inner, err := boxes(r, moov.start, moov.end)
	if err != nil {
		return Info{}, err
	}

	var info Info
	if mvhd, ok := find(inner, "mvhd"); ok {
		if info.Seconds, err = seconds(r, mvhd); err != nil {
			return Info{}, err
		}
	}
	for _, b := range inner {
		if b.kind != "trak" {
			continue
		}
		track, err := boxes(r, b.start, b.end)
		if err != nil {
			return Info{}, err
		}
		tkhd, ok := find(track, "tkhd")
		if !ok {
			continue
		}
		info.Width, info.Height, err = frame(r, tkhd)
		if err != nil {
			return Info{}, err
		}
		if info.Width > 0 && info.Height > 0 { // zero for sound
			return info, nil
		}
	}
	return Info{}, errors.New("mp4: no video track")
}

// errBadSize is a box that does not fit where it is.
var errBadSize = errors.New("bad size")

// CheckComplete reports a file that ends before its header says: a copy that
// was interrupted. It looks only at the outer boxes, not at the video itself.
func CheckComplete(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if _, err := boxes(f, 0, info.Size()); errors.Is(err, errBadSize) {
		return fmt.Errorf("%s is cut short, copy it again: %w", path, err)
	} else if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func find(bs []box, kind string) (box, bool) {
	for _, b := range bs {
		if b.kind == kind {
			return b, true
		}
	}
	return box{}, false
}

// boxes lists the boxes between start and end without reading their bodies.
func boxes(r io.ReadSeeker, start, end int64) ([]box, error) {
	var res []box
	for pos := start; pos+8 <= end; {
		head, err := readAt(r, pos, 8)
		if err != nil {
			return nil, err
		}
		size, body := int64(binary.BigEndian.Uint32(head)), pos+8
		switch size {
		case 0: // up to the end
			size = end - pos
		case 1: // the size is too big for 32 bits and goes after the type
			long, err := readAt(r, body, 8)
			if err != nil {
				return nil, err
			}
			size, body = int64(binary.BigEndian.Uint64(long)), body+8
		}
		if size < body-pos || size > end-pos {
			return nil, fmt.Errorf("mp4: box %q at %d: %w %d, %d left", head[4:8], pos, errBadSize, size, end-pos)
		}
		res = append(res, box{kind: string(head[4:8]), start: body, end: pos + size})
		pos += size
	}
	return res, nil
}

// seconds reads the length from an mvhd box.
func seconds(r io.ReadSeeker, b box) (int, error) {
	// version and flags, created, modified, timescale, duration: version 1
	// has 64 bits for the times and the duration
	version, err := readAt(r, b.start, 1)
	if err != nil {
		return 0, err
	}
	var scale, duration uint64
	if version[0] == 1 {
		d, err := readAt(r, b.start+20, 12)
		if err != nil {
			return 0, err
		}
		scale, duration = uint64(binary.BigEndian.Uint32(d)), binary.BigEndian.Uint64(d[4:])
	} else {
		d, err := readAt(r, b.start+12, 8)
		if err != nil {
			return 0, err
		}
		scale, duration = uint64(binary.BigEndian.Uint32(d)), uint64(binary.BigEndian.Uint32(d[4:]))
	}
	if scale == 0 {
		return 0, nil
	}
	return int(duration / scale), nil
}

// frame reads the frame size from a tkhd box.
func frame(r io.ReadSeeker, b box) (width, height int, err error) {
	// it ends with a 3x3 matrix of 32-bit numbers, the width and the height
	d, err := readAt(r, b.end-44, 44)
	if err != nil {
		return 0, 0, err
	}
	// 16.16 fixed point
	width = int(binary.BigEndian.Uint32(d[36:]) >> 16)
	height = int(binary.BigEndian.Uint32(d[40:]) >> 16)
	// a phone video on its side: the matrix turns it by 90 degrees
	if binary.BigEndian.Uint32(d) == 0 && binary.BigEndian.Uint32(d[4:]) != 0 {
		width, height = height, width
	}
	return width, height, nil
}

func readAt(r io.ReadSeeker, pos int64, n int) ([]byte, error) {
	if _, err := r.Seek(pos, io.SeekStart); err != nil {
		return nil, fmt.Errorf("mp4: %w", err)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, fmt.Errorf("mp4: %w", err)
	}
	return buf, nil
}
