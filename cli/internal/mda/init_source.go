package mda

// Port of crates/mda/src/init/source.rs: literals shared by the files that
// write project source. The string literal itself (`lit`) is sourceLit in
// channel.go.

import (
	"strings"
	"unicode"
)

// sourceOwner is owner as `connections.get` spells it.
func sourceOwner(owner ConnectionOwner) string {
	if owner == ConnectionOwnerAgent {
		return "agent"
	}
	return "user"
}

// sourceInComment is line with the characters Python (`\r`) or JavaScript
// (U+2028, U+2029) end a line on escaped, so Fleet text can't end the comment
// early. JSON string literals keep U+2028 raw, so commented blocks need this
// too.
func sourceInComment(line string) string {
	return strings.NewReplacer("\r", `\r`, "\u2028", `\u2028`, "\u2029", `\u2029`).Replace(line)
}

// sourceCommentedOut writes block under note with every line behind comment.
// Note lines are indented by noteIndent; block lines keep their own
// indentation, with the marker after it.
func sourceCommentedOut(out *strings.Builder, note, block, noteIndent, comment string) {
	for _, line := range splitLines(note) {
		out.WriteString(noteIndent + comment + sourceInComment(line) + "\n")
	}
	for _, line := range splitLines(block) {
		rest := strings.TrimLeftFunc(line, unicode.IsSpace)
		lead := line[:len(line)-len(rest)]
		out.WriteString(lead + comment + sourceInComment(rest) + "\n")
	}
}
