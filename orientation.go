package main

import (
	"bytes"
	"encoding/binary"
)

// JPEG cameras often store the rotation in EXIF instead of rotating pixels.
// Malformed or absent metadata leaves the image in its original orientation.
func jpegOrientation(data []byte) int {
	if len(data) < 2 || data[0] != 0xff || data[1] != 0xd8 {
		return 1
	}
	for at := 2; at+4 <= len(data); {
		if data[at] != 0xff {
			return 1
		}
		marker := data[at+1]
		if marker == 0xff {
			at++
			continue
		}
		if marker == 0xda || marker == 0xd9 {
			return 1
		}
		if marker == 0x01 || marker >= 0xd0 && marker <= 0xd7 {
			at += 2
			continue
		}
		size := int(binary.BigEndian.Uint16(data[at+2:]))
		if size < 2 || size > len(data)-at-2 {
			return 1
		}
		payload := data[at+4 : at+2+size]
		if marker == 0xe1 && bytes.HasPrefix(payload, []byte("Exif\x00\x00")) {
			return tiffOrientation(payload[6:])
		}
		at += 2 + size
	}
	return 1
}

func tiffOrientation(data []byte) int {
	if len(data) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(data[2:4]) != 42 {
		return 1
	}
	offset := uint64(order.Uint32(data[4:8]))
	if offset+2 > uint64(len(data)) {
		return 1
	}
	count := int(order.Uint16(data[offset:]))
	for i, at := 0, int(offset)+2; i < count && at+12 <= len(data); i, at = i+1, at+12 {
		if order.Uint16(data[at:]) == 0x112 && order.Uint16(data[at+2:]) == 3 && order.Uint32(data[at+4:]) == 1 {
			value := int(order.Uint16(data[at+8:]))
			if value >= 1 && value <= 8 {
				return value
			}
		}
	}
	return 1
}

func orientRGB(src []byte, w, h, orientation int) ([]byte, int, int) {
	if orientation < 2 || orientation > 8 {
		return src, w, h
	}
	ow, oh := w, h
	if orientation >= 5 {
		ow, oh = h, w
	}
	dst := make([]byte, len(src))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx, dy := x, y
			switch orientation {
			case 2:
				dx = w - 1 - x
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dy = h - 1 - y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			copy(dst[(dy*ow+dx)*3:][:3], src[(y*w+x)*3:][:3])
		}
	}
	return dst, ow, oh
}
