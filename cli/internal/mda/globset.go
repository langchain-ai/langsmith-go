package mda

// A port of the part of the Rust `globset` crate (0.4.22) that
// compile/sandbox_dockerfile.rs relies on: parsing a glob into tokens and
// matching a path against it. The Rust CLI's `.dockerignore` handling is
// written against globset's exact semantics (it probes how globset reads a
// character class to decide what to emit), so the semantics are reproduced
// here rather than approximated with another glob library.
//
// globset compiles a glob to a byte-oriented regular expression. This port
// builds the same expression for Go's regexp and matches it against the path
// with every byte widened to one rune, which keeps "one `?` matches one byte"
// and the byte-wise treatment of non-ASCII class members.

import (
	"fmt"
	"regexp"
	"strings"
)

// globOptions are the globset::GlobBuilder options the Rust CLI sets.
type globOptions struct {
	// literalSeparator requires a literal `/` to match a path separator.
	literalSeparator bool
	// backslashEscape makes `\` escape the next character.
	backslashEscape bool
}

type globTokenKind int

const (
	globLiteral globTokenKind = iota
	globAny
	globZeroOrMore
	globRecursivePrefix
	globRecursiveSuffix
	globRecursiveZeroOrMore
	globClass
	globAlternates
)

type globRange struct{ start, end rune }

type globToken struct {
	kind       globTokenKind
	literal    rune
	negated    bool
	ranges     []globRange
	alternates [][]globToken
}

// globErrorKind is globset::ErrorKind, as far as callers tell kinds apart.
type globErrorKind int

const (
	globErrOther globErrorKind = iota
	globErrUnclosedClass
)

// globError is globset::Error.
type globError struct {
	glob    string
	kind    globErrorKind
	message string
}

func (e *globError) Error() string {
	return fmt.Sprintf("error parsing glob '%s': %s", e.glob, e.message)
}

// globMatcher is a compiled glob (globset::GlobMatcher).
type globMatcher struct {
	re *regexp.Regexp
}

// isMatch reports whether the glob matches the whole path.
func (m globMatcher) isMatch(path string) bool {
	return m.re.MatchString(widenBytes(path))
}

// widenBytes maps every byte of text to the rune of the same value.
func widenBytes(text string) string {
	runes := make([]rune, len(text))
	for index := 0; index < len(text); index++ {
		runes[index] = rune(text[index])
	}
	return string(runes)
}

// compileGlob parses glob and compiles its matcher.
func compileGlob(glob string, options globOptions) (globMatcher, error) {
	parser := globParser{glob: glob, chars: []rune(glob), branches: [][]globToken{{}}, options: options}
	if err := parser.parse(); err != nil {
		return globMatcher{}, err
	}
	if len(parser.branches) > 1 {
		return globMatcher{}, parser.fail(globErrOther, "unclosed alternate group; missing '}' (maybe escape '{' with '[{]'?)")
	}
	var expression strings.Builder
	expression.WriteString("(?s)^")
	tokens := parser.branches[0]
	if len(tokens) == 1 && tokens[0].kind == globRecursivePrefix {
		// If the entire glob is just `**`, it matches everything.
		expression.WriteString(".*")
	} else {
		globTokensToRegex(options, tokens, &expression)
	}
	expression.WriteByte('$')
	re, err := regexp.Compile(expression.String())
	if err != nil {
		return globMatcher{}, &globError{glob: glob, message: err.Error()}
	}
	return globMatcher{re: re}, nil
}

// globEscapedLiteral writes char's UTF-8 bytes, each as a rune-valued escape,
// so the expression matches the widened haystack byte for byte.
func globEscapedLiteral(char rune) string {
	var out strings.Builder
	for _, b := range []byte(string(char)) {
		fmt.Fprintf(&out, `\x{%02x}`, b)
	}
	return out.String()
}

func globTokensToRegex(options globOptions, tokens []globToken, expression *strings.Builder) {
	for _, token := range tokens {
		switch token.kind {
		case globLiteral:
			expression.WriteString(globEscapedLiteral(token.literal))
		case globAny:
			if options.literalSeparator {
				expression.WriteString("[^/]")
			} else {
				expression.WriteString(".")
			}
		case globZeroOrMore:
			if options.literalSeparator {
				expression.WriteString("[^/]*")
			} else {
				expression.WriteString(".*")
			}
		case globRecursivePrefix:
			expression.WriteString("(?:/?|.*/)")
		case globRecursiveSuffix:
			expression.WriteString("/.*")
		case globRecursiveZeroOrMore:
			expression.WriteString("(?:/|/.*/)")
		case globClass:
			ranges := token.ranges
			if options.literalSeparator && !token.negated {
				ranges = nil
				for _, r := range token.ranges {
					switch {
					case r.start > '/' || r.end < '/':
						ranges = append(ranges, r)
					case r.start == '/' && r.end == '/':
						// Exclude '/'.
					case r.start == '/' && r.end > '/':
						ranges = append(ranges, globRange{'0', r.end})
					case r.start < '/' && r.end == '/':
						ranges = append(ranges, globRange{r.start, '.'})
					case r.start < '/' && r.end > '/':
						ranges = append(ranges, globRange{r.start, '.'}, globRange{'0', r.end})
					}
				}
			}
			if len(ranges) == 0 {
				// A non-negated class that only contained '/' cannot match
				// anything when literal_separator is enabled.
				expression.WriteString(`[^\s\S]`)
				continue
			}
			expression.WriteByte('[')
			if token.negated {
				expression.WriteByte('^')
				if options.literalSeparator {
					expression.WriteByte('/')
				}
			}
			for _, r := range ranges {
				expression.WriteString(globEscapedLiteral(r.start))
				if r.start != r.end {
					expression.WriteByte('-')
					expression.WriteString(globEscapedLiteral(r.end))
				}
			}
			expression.WriteByte(']')
		case globAlternates:
			var parts []string
			for _, branch := range token.alternates {
				var part strings.Builder
				globTokensToRegex(options, branch, &part)
				if part.Len() > 0 {
					parts = append(parts, part.String())
				}
			}
			// An empty set would make the alternation '()' an error.
			if len(parts) > 0 {
				expression.WriteString("(?:" + strings.Join(parts, "|") + ")")
			}
		}
	}
}

type globParser struct {
	glob string
	// chars is the glob; next indexes the character bump returns next.
	chars []rune
	next  int
	// alternatesStack marks the index in branches where each open
	// alternation started.
	alternatesStack []int
	// branches are the active alternation branches; tokens are added to the
	// last one.
	branches [][]globToken
	prev     rune
	hasPrev  bool
	cur      rune
	hasCur   bool
	options  globOptions
}

func (p *globParser) fail(kind globErrorKind, message string) error {
	return &globError{glob: p.glob, kind: kind, message: message}
}

func (p *globParser) unopened() error {
	return p.fail(globErrOther, "unopened alternate group; missing '{' (maybe escape '}' with '[}]'?)")
}

func (p *globParser) bump() (rune, bool) {
	p.prev, p.hasPrev = p.cur, p.hasCur
	if p.next < len(p.chars) {
		p.cur, p.hasCur = p.chars[p.next], true
		p.next++
	} else {
		p.cur, p.hasCur = 0, false
	}
	return p.cur, p.hasCur
}

func (p *globParser) peek() (rune, bool) {
	if p.next < len(p.chars) {
		return p.chars[p.next], true
	}
	return 0, false
}

func (p *globParser) parse() error {
	for {
		char, ok := p.bump()
		if !ok {
			return nil
		}
		var err error
		switch char {
		case '?':
			err = p.pushToken(globToken{kind: globAny})
		case '*':
			err = p.parseStar()
		case '[':
			err = p.parseClass()
		case '{':
			err = p.pushAlternate()
		case '}':
			err = p.popAlternate()
		case ',':
			err = p.parseComma()
		case '\\':
			err = p.parseBackslash()
		default:
			err = p.pushToken(globToken{kind: globLiteral, literal: char})
		}
		if err != nil {
			return err
		}
	}
}

func (p *globParser) pushAlternate() error {
	const maxAlternatesDepth = 100
	if len(p.alternatesStack) >= maxAlternatesDepth {
		return p.fail(globErrOther, "too many nested alternate groups")
	}
	p.alternatesStack = append(p.alternatesStack, len(p.branches))
	p.branches = append(p.branches, nil)
	return nil
}

func (p *globParser) popAlternate() error {
	if len(p.alternatesStack) == 0 {
		return p.unopened()
	}
	start := p.alternatesStack[len(p.alternatesStack)-1]
	p.alternatesStack = p.alternatesStack[:len(p.alternatesStack)-1]
	alternates := make([][]globToken, len(p.branches)-start)
	copy(alternates, p.branches[start:])
	p.branches = p.branches[:start]
	return p.pushToken(globToken{kind: globAlternates, alternates: alternates})
}

func (p *globParser) pushToken(token globToken) error {
	if len(p.branches) == 0 {
		return p.unopened()
	}
	last := len(p.branches) - 1
	p.branches[last] = append(p.branches[last], token)
	return nil
}

func (p *globParser) popToken() (globToken, error) {
	if len(p.branches) == 0 {
		return globToken{}, p.unopened()
	}
	last := len(p.branches) - 1
	tokens := p.branches[last]
	token := tokens[len(tokens)-1]
	p.branches[last] = tokens[:len(tokens)-1]
	return token, nil
}

func (p *globParser) haveTokens() (bool, error) {
	if len(p.branches) == 0 {
		return false, p.unopened()
	}
	return len(p.branches[len(p.branches)-1]) > 0, nil
}

func (p *globParser) parseComma() error {
	// Outside a group alternation a comma is not special.
	if len(p.alternatesStack) == 0 {
		return p.pushToken(globToken{kind: globLiteral, literal: ','})
	}
	p.branches = append(p.branches, nil)
	return nil
}

func (p *globParser) parseBackslash() error {
	if p.options.backslashEscape {
		char, ok := p.bump()
		if !ok {
			return p.fail(globErrOther, "dangling '\\'")
		}
		return p.pushToken(globToken{kind: globLiteral, literal: char})
	}
	return p.pushToken(globToken{kind: globLiteral, literal: '\\'})
}

func (p *globParser) pushZeroOrMoreTwice() error {
	if err := p.pushToken(globToken{kind: globZeroOrMore}); err != nil {
		return err
	}
	return p.pushToken(globToken{kind: globZeroOrMore})
}

func (p *globParser) parseStar() error {
	prev, hasPrev := p.prev, p.hasPrev
	if next, ok := p.peek(); !ok || next != '*' {
		return p.pushToken(globToken{kind: globZeroOrMore})
	}
	p.bump()
	have, err := p.haveTokens()
	if err != nil {
		return err
	}
	if !have {
		if next, ok := p.peek(); ok && next != '/' {
			return p.pushZeroOrMoreTwice()
		}
		if err := p.pushToken(globToken{kind: globRecursivePrefix}); err != nil {
			return err
		}
		p.bump()
		return nil
	}
	if !hasPrev || prev != '/' {
		if len(p.branches) <= 1 || !hasPrev || (prev != ',' && prev != '{') {
			return p.pushZeroOrMoreTwice()
		}
	}
	next, ok := p.peek()
	var isSuffix bool
	switch {
	case !ok:
		p.bump()
		isSuffix = true
	case (next == ',' || next == '}') && len(p.branches) >= 2:
		isSuffix = true
	case next == '/':
		p.bump()
	default:
		return p.pushZeroOrMoreTwice()
	}
	token, err := p.popToken()
	if err != nil {
		return err
	}
	switch {
	case token.kind == globRecursivePrefix, token.kind == globRecursiveSuffix:
		return p.pushToken(token)
	case isSuffix:
		return p.pushToken(globToken{kind: globRecursiveSuffix})
	}
	return p.pushToken(globToken{kind: globRecursiveZeroOrMore})
}

func (p *globParser) parseClass() error {
	var ranges []globRange
	extend := func(add rune) error {
		last := &ranges[len(ranges)-1]
		last.end = add
		if last.end < last.start {
			return p.fail(globErrOther, fmt.Sprintf("invalid range; '%c' > '%c'", last.start, last.end))
		}
		return nil
	}
	negated := false
	if next, ok := p.peek(); ok && (next == '!' || next == '^') {
		p.bump()
		negated = true
	}
	first, inRange := true, false
	for {
		char, ok := p.bump()
		if !ok {
			return p.fail(globErrUnclosedClass, "unclosed character class; missing ']'")
		}
		closed := false
		switch {
		case char == ']':
			if first {
				ranges = append(ranges, globRange{']', ']'})
			} else {
				closed = true
			}
		case char == '-':
			switch {
			case first:
				ranges = append(ranges, globRange{'-', '-'})
			case inRange:
				if err := extend('-'); err != nil {
					return err
				}
				inRange = false
			default:
				inRange = true
			}
		case char == '[' && !inRange && p.peekIs(':'):
			// POSIX character class syntax: [[:name:]].
			if class, ok := p.tryParsePosixClass(); ok {
				ranges = append(ranges, class...)
			} else {
				// Not a valid POSIX class: '[' is a literal.
				ranges = append(ranges, globRange{'[', '['})
			}
			inRange = false
		default:
			if inRange {
				if err := extend(char); err != nil {
					return err
				}
			} else {
				ranges = append(ranges, globRange{char, char})
			}
			inRange = false
		}
		if closed {
			break
		}
		first = false
	}
	if inRange {
		// The last character in the class was a '-': a literal.
		ranges = append(ranges, globRange{'-', '-'})
	}
	return p.pushToken(globToken{kind: globClass, negated: negated, ranges: ranges})
}

func (p *globParser) peekIs(char rune) bool {
	next, ok := p.peek()
	return ok && next == char
}

// tryParsePosixClass parses a POSIX class like `[:space:]` inside a bracket
// expression, after `[` was consumed and `:` peeked. The parser state is
// restored when the text is not shaped like one; a well-formed class with an
// unknown name is consumed, as globset consumes it.
func (p *globParser) tryParsePosixClass() ([]globRange, bool) {
	savedNext, savedPrev, savedHasPrev, savedCur, savedHasCur := p.next, p.prev, p.hasPrev, p.cur, p.hasCur
	restore := func() {
		p.next, p.prev, p.hasPrev, p.cur, p.hasCur = savedNext, savedPrev, savedHasPrev, savedCur, savedHasCur
	}
	if char, ok := p.bump(); !ok || char != ':' {
		restore()
		return nil, false
	}
	var name strings.Builder
	for {
		char, ok := p.bump()
		switch {
		case ok && char == ':' && p.peekIs(']'):
			p.bump()
			ranges, known := posixClassRanges[name.String()]
			return ranges, known
		case ok && char >= 'a' && char <= 'z' && name.Len() < 8:
			name.WriteRune(char)
		default:
			restore()
			return nil, false
		}
	}
}

var posixClassRanges = map[string][]globRange{
	"alnum":  {{'0', '9'}, {'A', 'Z'}, {'a', 'z'}},
	"alpha":  {{'A', 'Z'}, {'a', 'z'}},
	"blank":  {{'\t', '\t'}, {' ', ' '}},
	"cntrl":  {{0x00, 0x1f}, {0x7f, 0x7f}},
	"digit":  {{'0', '9'}},
	"graph":  {{'!', '~'}},
	"lower":  {{'a', 'z'}},
	"print":  {{' ', '~'}},
	"punct":  {{'!', '/'}, {':', '@'}, {'[', '`'}, {'{', '~'}},
	"space":  {{'\t', '\r'}, {' ', ' '}},
	"upper":  {{'A', 'Z'}},
	"xdigit": {{'0', '9'}, {'A', 'F'}, {'a', 'f'}},
}
