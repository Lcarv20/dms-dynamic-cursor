package xcursor

import (
	"encoding/binary"
	"fmt"
)

// Image is a single ARGB frame inside an Xcursor buffer.
type Image struct {
	Nominal       uint32
	Width, Height uint32
	XHot, YHot    uint32
	Delay         uint32

	// Pixels aliases the frame storage inside the Xcursor buffer, in
	// premultiplied BGRA byte order (Width*Height*4 bytes), so edits made
	// through it are visible in the buffer.
	Pixels []byte
}

// ForEachImage calls fn for every image chunk of an Xcursor buffer, in file
// order. Unlike RecolorBuffer it reports malformed chunks as errors instead of
// skipping them: callers that rewrite pixels must never act on a mis-parsed
// header.
func ForEachImage(data []byte, fn func(Image) error) error {
	if len(data) < 16 {
		return fmt.Errorf("buffer too short for Xcursor header")
	}
	if binary.LittleEndian.Uint32(data[0:4]) != XcursorMagic {
		return fmt.Errorf("invalid Xcursor magic: 0x%08x", binary.LittleEndian.Uint32(data[0:4]))
	}

	ntoc := int(binary.LittleEndian.Uint32(data[12:16]))
	if len(data) < 16+12*ntoc {
		return fmt.Errorf("truncated Xcursor TOC")
	}

	for i := 0; i < ntoc; i++ {
		toc := data[16+12*i:]
		if binary.LittleEndian.Uint32(toc[0:4]) != ChunkImage {
			continue
		}
		pos := int(binary.LittleEndian.Uint32(toc[8:12]))
		if pos < 0 || pos+36 > len(data) {
			return fmt.Errorf("image %d: chunk position %d out of range", i, pos)
		}

		head := data[pos:]
		if chunkType := binary.LittleEndian.Uint32(head[4:8]); chunkType != ChunkImage {
			return fmt.Errorf("image %d: chunk type 0x%08x is not an image", i, chunkType)
		}
		if headerLen := binary.LittleEndian.Uint32(head[0:4]); headerLen != 36 {
			return fmt.Errorf("image %d: unexpected image header length %d", i, headerLen)
		}

		w := int(binary.LittleEndian.Uint32(head[16:20]))
		h := int(binary.LittleEndian.Uint32(head[20:24]))
		end := pos + 36 + w*h*4
		if w < 0 || h < 0 || end > len(data) {
			return fmt.Errorf("image %d: %dx%d pixels exceed buffer", i, w, h)
		}

		img := Image{
			Nominal: binary.LittleEndian.Uint32(head[8:12]),
			Width:   uint32(w),
			Height:  uint32(h),
			XHot:    binary.LittleEndian.Uint32(head[24:28]),
			YHot:    binary.LittleEndian.Uint32(head[28:32]),
			Delay:   binary.LittleEndian.Uint32(head[32:36]),
			Pixels:  data[pos+36 : end],
		}
		if err := fn(img); err != nil {
			return fmt.Errorf("image %d (%dx%d): %w", i, w, h, err)
		}
	}
	return nil
}

// CountChromatic returns how many visible pixels of an Xcursor buffer have
// differing colour channels. The recolorer only reads the red channel, so any
// such pixel is collapsed to an arbitrary ink.
func CountChromatic(data []byte) int {
	n := 0
	_ = ForEachImage(data, func(img Image) error {
		for p := 0; p+4 <= len(img.Pixels); p += 4 {
			if img.Pixels[p+3] != 0 && (img.Pixels[p] != img.Pixels[p+1] || img.Pixels[p+1] != img.Pixels[p+2]) {
				n++
			}
		}
		return nil
	})
	return n
}
