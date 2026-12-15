package mda

import (
	"bytes"
	"fmt"
	"reflect"
	"testing"
)

func triggerIconPixel(pixels []byte, x, y int) triggerIconRGB {
	offset := (y*triggerIconImageSize + x) * triggerIconRGBChannels
	return triggerIconRGB{pixels[offset], pixels[offset+1], pixels[offset+2]}
}

func TestGenerateReturnsA512PixelRGBPNG(t *testing.T) {
	icon, err := generateTriggerIcon("Support Bot")
	if err != nil {
		t.Fatal(err)
	}
	want := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x02\x00\x00\x00\x02\x00\x08\x02")
	if len(icon.png) < 26 || !bytes.Equal(icon.png[:26], want) {
		t.Fatalf("png starts %q", icon.png[:min(len(icon.png), 26)])
	}
	if err := validateSlackIcon(icon.png); err != nil {
		t.Fatalf("generated icon is not a valid Slack icon: %v", err)
	}
}

func TestGenerateIsStableForTheSameName(t *testing.T) {
	first, err := generateTriggerIcon("Support Bot")
	if err != nil {
		t.Fatal(err)
	}
	second, err := generateTriggerIcon("Support Bot")
	if err != nil || !reflect.DeepEqual(first, second) {
		t.Fatalf("icons differ, err = %v", err)
	}
}

// The hash and the generator decide the icon, so a name keeps its icon only
// while they stay FNV-1a and xorshift32 (13, 17, 5).
func TestIconHashAndRandomSequenceAreStable(t *testing.T) {
	if hash := triggerIconFNV1a("Support Bot"); hash != triggerIconFNV1aReference("Support Bot") {
		t.Fatalf("hash = %#x", hash)
	}
	random := newXorShift32(1)
	if first := random.next(); first != 270369 {
		t.Fatalf("xorshift32(1) = %d", first)
	}
	if zero := newXorShift32(0); uint32(*zero) != 0x9e3779b9 {
		t.Fatalf("zero seed = %#x", uint32(*zero))
	}
}

// triggerIconFNV1aReference is FNV-1a over the bytes of an ASCII name, which
// are its UTF-16 code units.
func triggerIconFNV1aReference(name string) uint32 {
	hash := uint32(0x811c9dc5)
	for _, char := range []byte(name) {
		hash ^= uint32(char)
		hash *= 0x01000193
	}
	return hash
}

func TestGeneratedBackgroundMatchesTheRenderedBackground(t *testing.T) {
	model := newTriggerIconModel("Support Bot")
	pixels := renderTriggerIcon(&model)
	icon, err := generateTriggerIcon("Support Bot")
	if err != nil {
		t.Fatal(err)
	}
	if want := triggerIconHexColor(triggerIconPixel(pixels, 0, 0)); icon.backgroundColor != want {
		t.Fatalf("background = %s, want %s", icon.backgroundColor, want)
	}
}

func TestIconModelUsesEveryLCColorPair(t *testing.T) {
	expected := map[triggerIconColors]bool{
		{triggerIconRGB{0x7f, 0xc8, 0xff}, triggerIconRGB{0x07, 0x16, 0x22}}: true,
		{triggerIconRGB{0xe3, 0xff, 0x8f}, triggerIconRGB{0x1b, 0x22, 0x07}}: true,
		{triggerIconRGB{0xb2, 0x7d, 0x75}, triggerIconRGB{0x22, 0x0b, 0x07}}: true,
		{triggerIconRGB{0xc7, 0x8e, 0xad}, triggerIconRGB{0x22, 0x07, 0x16}}: true,
		{triggerIconRGB{0xd5, 0xc3, 0xf7}, triggerIconRGB{0x10, 0x07, 0x22}}: true,
	}
	actual := map[triggerIconColors]bool{}
	for index := range 100 {
		model := newTriggerIconModel(fmt.Sprintf("Slack Bot %d", index))
		actual[triggerIconColors{model.foreground, model.background}] = true
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("color pairs = %v", actual)
	}
}

func TestRenderKeepsTheOuterPaddingAtTheBackgroundColor(t *testing.T) {
	model := newTriggerIconModel("Support Bot")
	pixels := renderTriggerIcon(&model)
	inGlyph := func(value int) bool {
		return value >= triggerIconPadding && value < triggerIconPadding+triggerIconGlyphSize
	}
	for y := range triggerIconImageSize {
		for x := range triggerIconImageSize {
			if (!inGlyph(x) || !inGlyph(y)) && triggerIconPixel(pixels, x, y) != model.background {
				t.Fatalf("pixel (%d, %d) is not the background", x, y)
			}
		}
	}
}

func TestRenderUsesOnlyTheSelectedPaletteColors(t *testing.T) {
	model := newTriggerIconModel("Support Bot")
	pixels := renderTriggerIcon(&model)
	actual := map[triggerIconRGB]bool{}
	for offset := 0; offset < len(pixels); offset += triggerIconRGBChannels {
		actual[triggerIconRGB{pixels[offset], pixels[offset+1], pixels[offset+2]}] = true
	}
	expected := map[triggerIconRGB]bool{model.background: true, model.foreground: true}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("colors = %v", actual)
	}
}

func TestRenderPaintsOccupiedCellsAsSolidCircles(t *testing.T) {
	model := newTriggerIconModel("Support Bot")
	model.pattern = triggerIconPattern{}
	model.pattern[0] = true
	pixels := renderTriggerIcon(&model)

	left := triggerIconPadding + 5
	top := triggerIconPadding + 5
	center := triggerIconPadding + triggerIconCellSize/2
	if got := triggerIconPixel(pixels, left, top); got != model.background {
		t.Errorf("corner = %v", got)
	}
	if got := triggerIconPixel(pixels, center, top); got != model.foreground {
		t.Errorf("top edge = %v", got)
	}
	if got := triggerIconPixel(pixels, center, center); got != model.foreground {
		t.Errorf("center = %v", got)
	}
}

func TestRenderUsesOriginalVisibleOuterPadding(t *testing.T) {
	model := newTriggerIconModel("Support Bot")
	for index := range model.pattern {
		model.pattern[index] = true
	}
	pixels := renderTriggerIcon(&model)
	if triggerIconPixel(pixels, 101, 123) != model.background || triggerIconPixel(pixels, 102, 123) != model.foreground {
		t.Fatalf("pixels = %v, %v", triggerIconPixel(pixels, 101, 123), triggerIconPixel(pixels, 102, 123))
	}
}

func TestGlyphUsesASixBySixGrid(t *testing.T) {
	got := [5]int{triggerIconGridSize, triggerIconCellSize, triggerIconDotSize, triggerIconGlyphSize, triggerIconPadding}
	if got != [5]int{6, 53, 43, 318, 97} {
		t.Fatalf("geometry = %v", got)
	}
}

func TestGeneratedPatternsTouchAllFourGridEdges(t *testing.T) {
	for index := range 1000 {
		model := newTriggerIconModel(fmt.Sprintf("Slack Bot %d", index))
		if !triggerIconTouchesAllEdges(&model.pattern, model.foldRows) {
			t.Fatalf("pattern for Slack Bot %d does not touch every edge", index)
		}
	}
}

func TestRenderPaintsALighterGlyph(t *testing.T) {
	model := newTriggerIconModel("Support Bot")
	pixels := renderTriggerIcon(&model)
	brightness := func(color triggerIconRGB) int { return int(color[0]) + int(color[1]) + int(color[2]) }
	background := brightness(model.background)
	for y := range triggerIconImageSize {
		for x := range triggerIconImageSize {
			if brightness(triggerIconPixel(pixels, x, y)) > background {
				return
			}
		}
	}
	t.Fatal("no pixel is lighter than the background")
}
