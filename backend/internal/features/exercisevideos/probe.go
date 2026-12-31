package exercisevideos

import (
	"encoding/binary"
	"io"
)

// probe reads the type and length of an MP4 or QuickTime file from its boxes. ok is false for anything else.
func probe(file io.ReaderAt, size int64) (contentType string, seconds int, ok bool) {
	brand := make([]byte, 12)
	if _, err := file.ReadAt(brand, 0); err != nil || string(brand[4:8]) != "ftyp" {
		return "", 0, false
	}
	contentType = "video/mp4"
	if string(brand[8:12]) == "qt  " {
		contentType = "video/quicktime"
	}
	start, end, found := box(file, 0, size, "moov")
	if found {
		start, end, found = box(file, start, end, "mvhd")
	}
	if !found {
		return "", 0, false
	}
	header := make([]byte, 32)
	if n, _ := file.ReadAt(header, start); int64(n) < min(end-start, 20) {
		return "", 0, false
	}
	// Version 1 keeps the times in 8 bytes instead of 4.
	timescale, duration := uint64(binary.BigEndian.Uint32(header[12:])), uint64(binary.BigEndian.Uint32(header[16:]))
	if header[0] == 1 {
		timescale, duration = uint64(binary.BigEndian.Uint32(header[20:])), binary.BigEndian.Uint64(header[24:])
	}
	if timescale == 0 || duration == 0 || duration/timescale > 1<<30 {
		return "", 0, false
	}
	return contentType, int((duration + timescale - 1) / timescale), true
}

// box finds the content of the first box of that name between from and to.
func box(file io.ReaderAt, from, to int64, name string) (start, end int64, ok bool) {
	header := make([]byte, 16)
	for from+8 <= to {
		n, _ := file.ReadAt(header, from)
		if n < 8 {
			break
		}
		length, skip := int64(binary.BigEndian.Uint32(header)), int64(8)
		switch length {
		case 0:
			length = to - from
		case 1:
			if n < 16 {
				return 0, 0, false
			}
			length, skip = int64(binary.BigEndian.Uint64(header[8:])), 16
		}
		if length < skip || length > to-from {
			break
		}
		if string(header[4:8]) == name {
			return from + skip, from + length, true
		}
		from += length
	}
	return 0, 0, false
}
