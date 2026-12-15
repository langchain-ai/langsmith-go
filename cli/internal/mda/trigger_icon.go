package mda

// Port of crates/mda/src/deploy/trigger_icon.rs: the icon deploy draws for a
// Slack app whose channel names none. The name picks a mirrored 6x6 dot
// pattern and one of five color pairs, so an agent keeps its icon across
// deploys.
//
// The pixels match the Rust CLI's. The PNG's compressed bytes need not: zlib
// streams differ between encoders, and both decode to the same image.

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"unicode/utf16"
)

const (
	triggerIconImageSize   = 512
	triggerIconGridSize    = 6
	triggerIconCellSize    = 53
	triggerIconDotSize     = 43
	triggerIconGlyphSize   = triggerIconGridSize * triggerIconCellSize
	triggerIconPadding     = (triggerIconImageSize - triggerIconGlyphSize) / 2
	triggerIconRGBChannels = 3
	// triggerIconPatternSize is half the grid: the other half mirrors it.
	triggerIconPatternSize = triggerIconGridSize * triggerIconGridSize / 2
)

type triggerIconRGB [triggerIconRGBChannels]byte

type triggerIconColors struct {
	foreground triggerIconRGB
	background triggerIconRGB
}

var triggerIconPalette = [5]triggerIconColors{
	{foreground: triggerIconRGB{0x7f, 0xc8, 0xff}, background: triggerIconRGB{0x07, 0x16, 0x22}},
	{foreground: triggerIconRGB{0xe3, 0xff, 0x8f}, background: triggerIconRGB{0x1b, 0x22, 0x07}},
	{foreground: triggerIconRGB{0xb2, 0x7d, 0x75}, background: triggerIconRGB{0x22, 0x0b, 0x07}},
	{foreground: triggerIconRGB{0xc7, 0x8e, 0xad}, background: triggerIconRGB{0x22, 0x07, 0x16}},
	{foreground: triggerIconRGB{0xd5, 0xc3, 0xf7}, background: triggerIconRGB{0x10, 0x07, 0x22}},
}

type triggerIconPattern [triggerIconPatternSize]bool

type triggerIconModel struct {
	pattern    triggerIconPattern
	foldRows   bool
	foreground triggerIconRGB
	background triggerIconRGB
}

// generatedIcon is a generated icon: a 512x512 RGB PNG and the color behind
// its glyph, as `#rrggbb`.
type generatedIcon struct {
	png             []byte
	backgroundColor string
}

// generateTriggerIcon draws the icon for an app named name.
func generateTriggerIcon(name string) (generatedIcon, error) {
	model := newTriggerIconModel(name)
	png, err := encodeTriggerIconPNG(renderTriggerIcon(&model))
	if err != nil {
		return generatedIcon{}, err
	}
	return generatedIcon{png: png, backgroundColor: triggerIconHexColor(model.background)}, nil
}

// renderTriggerIcon is the icon's pixels, row by row, three bytes each.
func renderTriggerIcon(model *triggerIconModel) []byte {
	pixels := bytes.Repeat(model.background[:], triggerIconImageSize*triggerIconImageSize)
	for row := range triggerIconGridSize {
		for column := range triggerIconGridSize {
			if model.pattern[triggerIconMirroredIndex(row, column, model.foldRows)] {
				paintTriggerIconDot(pixels, row, column, model.foreground)
			}
		}
	}
	return pixels
}

func newTriggerIconModel(name string) triggerIconModel {
	random := newXorShift32(triggerIconFNV1a(name))
	draw := func() (triggerIconPattern, bool) {
		var pattern triggerIconPattern
		for index := range pattern {
			pattern[index] = random.nextBool()
		}
		return pattern, random.nextBool()
	}
	pattern, foldRows := draw()
	for attempt := 1; attempt < 64 && !triggerIconTouchesAllEdges(&pattern, foldRows); attempt++ {
		pattern, foldRows = draw()
	}
	if !triggerIconTouchesAllEdges(&pattern, foldRows) {
		for index := range pattern {
			pattern[index] = true
		}
	}
	colors := triggerIconPalette[random.next()%uint32(len(triggerIconPalette))]
	return triggerIconModel{
		pattern:    pattern,
		foldRows:   foldRows,
		foreground: colors.foreground,
		background: colors.background,
	}
}

// triggerIconTouchesAllEdges reports whether the pattern has a dot on each
// edge of the grid, so the glyph fills its square.
func triggerIconTouchesAllEdges(pattern *triggerIconPattern, foldRows bool) bool {
	last := triggerIconGridSize - 1
	var top, bottom, left, right bool
	for index := range triggerIconGridSize {
		top = top || pattern[triggerIconMirroredIndex(0, index, foldRows)]
		bottom = bottom || pattern[triggerIconMirroredIndex(last, index, foldRows)]
		left = left || pattern[triggerIconMirroredIndex(index, 0, foldRows)]
		right = right || pattern[triggerIconMirroredIndex(index, last, foldRows)]
	}
	return top && bottom && left && right
}

// triggerIconMirroredIndex is the pattern entry a grid cell shows: the grid
// mirrors top to bottom when foldRows, else left to right.
func triggerIconMirroredIndex(row, column int, foldRows bool) int {
	last := triggerIconGridSize - 1
	if foldRows {
		return min(row, last-row)*triggerIconGridSize + column
	}
	return row*(triggerIconGridSize/2) + min(column, last-column)
}

func paintTriggerIconDot(pixels []byte, row, column int, color triggerIconRGB) {
	inset := (triggerIconCellSize - triggerIconDotSize) / 2
	left := triggerIconPadding + column*triggerIconCellSize + inset
	top := triggerIconPadding + row*triggerIconCellSize + inset
	for dotY := range triggerIconDotSize {
		deltaY := 2*dotY + 1 - triggerIconDotSize
		for dotX := range triggerIconDotSize {
			deltaX := 2*dotX + 1 - triggerIconDotSize
			if deltaX*deltaX+deltaY*deltaY > triggerIconDotSize*triggerIconDotSize {
				continue
			}
			offset := ((top+dotY)*triggerIconImageSize + left + dotX) * triggerIconRGBChannels
			copy(pixels[offset:offset+triggerIconRGBChannels], color[:])
		}
	}
}

// triggerIconFNV1a is 32-bit FNV-1a over the name's UTF-16 code units.
func triggerIconFNV1a(name string) uint32 {
	hash := uint32(0x811c9dc5)
	for _, codeUnit := range utf16.Encode([]rune(name)) {
		hash = (hash ^ uint32(codeUnit)) * 0x01000193
	}
	return hash
}

type xorShift32 uint32

func newXorShift32(seed uint32) *xorShift32 {
	if seed == 0 {
		seed = 0x9e3779b9
	}
	state := xorShift32(seed)
	return &state
}

func (x *xorShift32) next() uint32 {
	state := uint32(*x)
	state ^= state << 13
	state ^= state >> 17
	state ^= state << 5
	*x = xorShift32(state)
	return state
}

func (x *xorShift32) nextBool() bool {
	return x.next() < 0x80000000
}

func triggerIconHexColor(color triggerIconRGB) string {
	return fmt.Sprintf("#%02x%02x%02x", color[0], color[1], color[2])
}

func encodeTriggerIconPNG(pixels []byte) ([]byte, error) {
	rowBytes := triggerIconImageSize * triggerIconRGBChannels
	scanlines := make([]byte, 0, triggerIconImageSize*(rowBytes+1))
	for start := 0; start+rowBytes <= len(pixels); start += rowBytes {
		// Each scanline starts with its filter type: none.
		scanlines = append(scanlines, 0)
		scanlines = append(scanlines, pixels[start:start+rowBytes]...)
	}

	var compressed bytes.Buffer
	encoder := zlib.NewWriter(&compressed)
	if _, err := encoder.Write(scanlines); err != nil {
		return nil, fmt.Errorf("failed to encode generated channel icon: %w", err)
	}
	if err := encoder.Close(); err != nil {
		return nil, fmt.Errorf("failed to finish generated channel icon: %w", err)
	}

	png := make([]byte, 0, compressed.Len()+57)
	png = append(png, "\x89PNG\r\n\x1a\n"...)
	header := make([]byte, 13)
	binary.BigEndian.PutUint32(header[0:4], triggerIconImageSize)
	binary.BigEndian.PutUint32(header[4:8], triggerIconImageSize)
	// 8 bits per channel, RGB, and the only compression, filter and interlace
	// methods PNG defines.
	copy(header[8:], []byte{8, 2, 0, 0, 0})
	png = appendPNGChunk(png, "IHDR", header)
	png = appendPNGChunk(png, "IDAT", compressed.Bytes())
	png = appendPNGChunk(png, "IEND", nil)
	return png, nil
}

func appendPNGChunk(png []byte, kind string, data []byte) []byte {
	png = binary.BigEndian.AppendUint32(png, uint32(len(data)))
	png = append(png, kind...)
	png = append(png, data...)
	crc := crc32.NewIEEE()
	crc.Write([]byte(kind))
	crc.Write(data)
	return binary.BigEndian.AppendUint32(png, crc.Sum32())
}
