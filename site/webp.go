package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"html/template"
	"image/png"
	"slices"
	"strings"
)

// Screenshots are served as WebP copies at a few display widths, with the
// PNG as the fallback and as the full-quality image the lightbox ends on.
// Go has no WebP encoder, so site/tools/webp.py writes the copies next to
// each PNG and records in media.json the PNG's SHA-256 and the widths it
// wrote; the build checks that every copy is there, has its width and was
// made from the current PNG and crop box.

// webpStdWidths are the display widths of the copies. An image narrower
// than the last one also gets a copy at its own width, never a larger one.
var webpStdWidths = []int{800, 1200, 1800}

// webpWidths are the widths of the copies of an image w pixels wide.
func webpWidths(w int) []int {
	var out []int
	for _, sw := range webpStdWidths {
		if sw < w {
			out = append(out, sw)
		}
	}
	if last := webpStdWidths[len(webpStdWidths)-1]; w <= last {
		out = append(out, w)
	}
	return out
}

// webpName is the file name of an image's copy at width w:
// api-light.png -> api-light-800w.webp, api-light-crop.png ->
// api-light-crop-800w.webp.
func webpName(png string, w int) string {
	return fmt.Sprintf("%s-%dw.webp", strings.TrimSuffix(png, ".png"), w)
}

// sourceOfWebP returns the PNG a copy was made from and its width.
func sourceOfWebP(name string) (string, int, bool) {
	stem, ok := strings.CutSuffix(name, "w.webp")
	if !ok {
		return "", 0, false
	}
	i := strings.LastIndexByte(stem, '-')
	if i < 0 {
		return "", 0, false
	}
	var w int
	if _, err := fmt.Sscanf(stem[i+1:], "%d", &w); err != nil || fmt.Sprint(w) != stem[i+1:] {
		return "", 0, false
	}
	return stem[:i] + ".png", w, true
}

// srcset is the srcset of an image's copies (src a /media/ path).
func srcset(src string, widths []int) template.Srcset {
	var parts []string
	for _, w := range widths {
		parts = append(parts, fmt.Sprintf("%s %dw", webpName(src, w), w))
	}
	return template.Srcset(strings.Join(parts, ", "))
}

// webpWidth reads the canvas width from a WebP file's header (VP8X, VP8
// or VP8L), or 0 when the data is not a WebP image.
func webpWidth(data []byte) int {
	if len(data) < 30 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return 0
	}
	switch string(data[12:16]) {
	case "VP8X":
		return 1 + (int(data[24]) | int(data[25])<<8 | int(data[26])<<16)
	case "VP8 ":
		return int(binary.LittleEndian.Uint16(data[26:28]) & 0x3fff)
	case "VP8L":
		if data[20] != 0x2f {
			return 0
		}
		return 1 + int(binary.LittleEndian.Uint16(data[21:23])&0x3fff)
	}
	return 0
}

// checkWebP enforces the WebP copies of every screenshot: a record in
// media.json made from the current PNG and crop box, the widths that
// webpWidths gives, and every copy present with that width. Copies with
// no screenshot are reported by checkMedia.
func (s *site) checkWebP(f mediaFile) {
	data, ok := s.out["media/"+f.File]
	if !ok || !strings.HasSuffix(f.File, ".png") {
		return // reported by checkMedia
	}
	retake := "run python3 site/tools/webp.py"
	if f.WebP == nil {
		s.fail("media.json %s: no WebP copies recorded: %s", f.File, retake)
		return
	}
	sum := sha256.Sum256(data)
	if f.WebP.PNGSHA256 != hex.EncodeToString(sum[:]) {
		s.fail("media.json %s: the WebP copies were made from another PNG: %s", f.File, retake)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		s.fail("media.json %s: %v", f.File, err)
		return
	}
	s.checkCopies(f.File, f.WebP.Widths, webpWidths(cfg.Width), retake)
	switch {
	case f.Crop == nil && (f.WebP.CropFrom != nil || len(f.WebP.CropWidths) > 0):
		s.fail("media.json %s: WebP copies of a crop box the entry no longer has: %s", f.File, retake)
	case f.Crop != nil && (f.WebP.CropFrom == nil || *f.WebP.CropFrom != *f.Crop):
		s.fail("media.json %s: the WebP copies of its crop were made from another crop box: %s", f.File, retake)
	case f.Crop != nil:
		s.checkCopies(cropName(f.File), f.WebP.CropWidths, webpWidths(f.Crop.W), retake)
	}
}

func (s *site) checkCopies(png string, listed, want []int, retake string) {
	if !slices.Equal(listed, want) {
		s.fail("media.json %s: WebP widths %v, want %v: %s", png, listed, want, retake)
	}
	for _, w := range want {
		name := webpName(png, w)
		data, ok := s.out["media/"+name]
		switch {
		case !ok:
			s.fail("site/media has no %s: %s", name, retake)
		case webpWidth(data) != w:
			s.fail("site/media/%s is %d px wide, not %d: %s", name, webpWidth(data), w, retake)
		}
	}
}
