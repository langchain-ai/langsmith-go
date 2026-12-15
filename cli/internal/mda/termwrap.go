package mda

// Port of the textwrap crate's wrapping as the cliclack notes of `mda init` and
// `mda evals init` use it, for the text those notes hold.

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// termwrap wraps each line of text to width columns, as cliclack does before
// boxing a note.
func termwrap(text string, width int) []string {
	var lines []string
	for _, line := range splitLines(text) {
		lines = append(lines, textwrapLine(line, max(width, 0))...)
	}
	if len(lines) == 0 {
		lines = []string{""}
	}
	return lines
}

// wrapWord is a run of text that stays on one line, and the spaces after it.
type wrapWord struct {
	text       string
	whitespace int
}

func (w wrapWord) width() int { return utf8.RuneCountInString(w.text) }

// textwrapLine is textwrap::wrap for one line with the crate's defaults:
// break opportunities from the text, hyphenated words split after their
// hyphens, over-long words broken, and lines chosen for the least raggedness.
func textwrapLine(line string, width int) []string {
	if len(line) < width {
		return []string{strings.TrimRight(line, " ")}
	}
	var words []wrapWord
	for _, word := range wrapWords(line) {
		words = append(words, breakWrapWord(word, width)...)
	}
	var lines []string
	for _, span := range wrapOptimalFit(words, width) {
		var text strings.Builder
		for index, word := range span {
			text.WriteString(word.text)
			if index+1 < len(span) {
				text.WriteString(strings.Repeat(" ", word.whitespace))
			}
		}
		lines = append(lines, text.String())
	}
	if len(lines) == 0 {
		lines = []string{""}
	}
	return lines
}

// wrapWords splits line where it may break. The Rust CLI takes the
// opportunities from the Unicode line-breaking algorithm; this is the part of
// it the CLI's notes exercise: after spaces, after a `/` (or `!`, `?`, `|`,
// `}`) that a letter follows, and after a hyphen between two alphanumerics.
func wrapWords(line string) []wrapWord {
	runes := []rune(line)
	var words []wrapWord
	start := 0
	flush := func(end int) {
		text := strings.TrimRight(string(runes[start:end]), " ")
		words = append(words, wrapWord{text: text, whitespace: end - start - utf8.RuneCountInString(text)})
		start = end
	}
	alphanumeric := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	for index := 1; index < len(runes); index++ {
		prev, next := runes[index-1], runes[index]
		switch {
		case prev == ' ' && next != ' ':
			flush(index)
		case strings.ContainsRune("/!?|}", prev) && unicode.IsLetter(next):
			flush(index)
		case prev == '-' && index >= 2 && alphanumeric(runes[index-2]) && alphanumeric(next):
			flush(index)
		}
	}
	if start < len(runes) {
		flush(len(runes))
	}
	return words
}

// breakWrapWord breaks a word wider than a line into line-sized pieces.
func breakWrapWord(word wrapWord, width int) []wrapWord {
	if word.width() <= width {
		return []wrapWord{word}
	}
	runes := []rune(word.text)
	size := max(width, 1)
	var pieces []wrapWord
	for len(runes) > size {
		pieces = append(pieces, wrapWord{text: string(runes[:size])})
		runes = runes[size:]
	}
	return append(pieces, wrapWord{text: string(runes), whitespace: word.whitespace})
}

// wrapOptimalFit is textwrap's optimal-fit algorithm with its default
// penalties: each line costs 1000, an overflowing column 2500, a gap its
// square, and a last line of one word shorter than a quarter of the width 25.
func wrapOptimalFit(words []wrapWord, width int) [][]wrapWord {
	count := len(words)
	if count == 0 {
		return nil
	}
	widths := make([]float64, count+1)
	for index, word := range words {
		widths[index+1] = widths[index] + float64(word.width()+word.whitespace)
	}
	target := float64(max(width, 1))
	cost := make([]float64, count+1)
	from := make([]int, count+1)
	for end := 1; end <= count; end++ {
		best := -1
		for begin := 0; begin < end; begin++ {
			lineWidth := widths[end] - widths[begin] - float64(words[end-1].whitespace)
			total := cost[begin] + 1000
			switch {
			case lineWidth > target:
				total += (lineWidth - target) * 2500
			case end < count:
				total += (target - lineWidth) * (target - lineWidth)
			case begin+1 == end && lineWidth < target/4:
				total += 25
			}
			if best < 0 || total < cost[end] {
				best, cost[end] = begin, total
			}
		}
		from[end] = best
	}
	var lines [][]wrapWord
	for end := count; end > 0; end = from[end] {
		lines = append(lines, words[from[end]:end])
	}
	for left, right := 0, len(lines)-1; left < right; left, right = left+1, right-1 {
		lines[left], lines[right] = lines[right], lines[left]
	}
	return lines
}
