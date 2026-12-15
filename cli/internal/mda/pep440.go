package mda

// PEP 440 versions and version specifiers, as far as `requires-python`
// resolution needs them. The Rust CLI uses the uv-pep440 crate (0.0.105); this
// file ports its specifier parser, its version parser and ordering, and
// `VersionSpecifier::contains`, with the crate's error messages
// (uv-pep440's version.rs and version_specifier.rs).

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type pepPrereleaseKind int

const (
	pepAlpha pepPrereleaseKind = iota
	pepBeta
	pepRc
)

func (k pepPrereleaseKind) String() string {
	return [...]string{"a", "b", "rc"}[k]
}

type pepLocalSegment struct {
	numeric bool
	number  uint64
	text    string
}

type pepVersion struct {
	epoch   uint64
	release []uint64
	hasPre  bool
	preKind pepPrereleaseKind
	preNum  uint64
	post    *uint64
	dev     *uint64
	local   []pepLocalSegment
}

func newPepVersion(release ...uint64) pepVersion {
	return pepVersion{release: release}
}

func (v pepVersion) String() string {
	var out strings.Builder
	if v.epoch != 0 {
		fmt.Fprintf(&out, "%d!", v.epoch)
	}
	for i, n := range v.release {
		if i != 0 {
			out.WriteByte('.')
		}
		out.WriteString(strconv.FormatUint(n, 10))
	}
	if v.hasPre {
		fmt.Fprintf(&out, "%s%d", v.preKind, v.preNum)
	}
	if v.post != nil {
		fmt.Fprintf(&out, ".post%d", *v.post)
	}
	if v.dev != nil {
		fmt.Fprintf(&out, ".dev%d", *v.dev)
	}
	if len(v.local) != 0 {
		out.WriteByte('+')
		out.WriteString(v.localString())
	}
	return out.String()
}

func (v pepVersion) localString() string {
	parts := make([]string, len(v.local))
	for i, segment := range v.local {
		if segment.numeric {
			parts[i] = strconv.FormatUint(segment.number, 10)
		} else {
			parts[i] = segment.text
		}
	}
	return strings.Join(parts, ".")
}

func (v pepVersion) anyPrerelease() bool { return v.hasPre || v.dev != nil }

func compareUint(a, b uint64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// comparePepRelease compares release segments, padding the shorter with zeros.
func comparePepRelease(a, b []uint64) int {
	for i := 0; i < max(len(a), len(b)); i++ {
		var x, y uint64
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if c := compareUint(x, y); c != 0 {
			return c
		}
	}
	return 0
}

type pepSortKey struct {
	stage   uint64
	pre     uint64
	hasPost bool
	post    uint64
	dev     uint64
}

// sortKey is uv-pep440's sortable_tuple, without the local segment.
func (v pepVersion) sortKey(post, dev *uint64) pepSortKey {
	const maxUint = ^uint64(0)
	devOrMax := maxUint
	if dev != nil {
		devOrMax = *dev
	}
	key := pepSortKey{}
	if post != nil {
		key.hasPost, key.post = true, *post
	}
	switch {
	case !v.hasPre && post == nil && dev != nil:
		return pepSortKey{stage: 1, dev: *dev}
	case v.hasPre:
		key.stage = 2 + uint64(v.preKind)
		key.pre = v.preNum
		key.dev = devOrMax
	case post == nil:
		return pepSortKey{stage: 5}
	default:
		key.stage = 6
		key.dev = devOrMax
	}
	return key
}

func comparePepSortKey(a, b pepSortKey) int {
	if c := compareUint(a.stage, b.stage); c != 0 {
		return c
	}
	if c := compareUint(a.pre, b.pre); c != 0 {
		return c
	}
	if a.hasPost != b.hasPost {
		if b.hasPost {
			return -1
		}
		return 1
	}
	if c := compareUint(a.post, b.post); c != 0 {
		return c
	}
	return compareUint(a.dev, b.dev)
}

func comparePepLocal(a, b []pepLocalSegment) int {
	for i := 0; i < min(len(a), len(b)); i++ {
		x, y := a[i], b[i]
		switch {
		case x.numeric && y.numeric:
			if c := compareUint(x.number, y.number); c != 0 {
				return c
			}
		case x.numeric:
			// A numeric segment sorts after a string segment.
			return 1
		case y.numeric:
			return -1
		default:
			if c := strings.Compare(x.text, y.text); c != 0 {
				return c
			}
		}
	}
	return compareUint(uint64(len(a)), uint64(len(b)))
}

func (v pepVersion) compare(other pepVersion) int {
	if c := compareUint(v.epoch, other.epoch); c != 0 {
		return c
	}
	if c := comparePepRelease(v.release, other.release); c != 0 {
		return c
	}
	if c := comparePepSortKey(v.sortKey(v.post, v.dev), other.sortKey(other.post, other.dev)); c != 0 {
		return c
	}
	return comparePepLocal(v.local, other.local)
}

// withoutPostAndDevEquals reports whether v, ignoring its post and dev
// releases, equals other.
func (v pepVersion) withoutPostAndDevEquals(other pepVersion) bool {
	return v.epoch == other.epoch &&
		comparePepRelease(v.release, other.release) == 0 &&
		comparePepSortKey(v.sortKey(nil, nil), other.sortKey(other.post, other.dev)) == 0 &&
		comparePepLocal(v.local, other.local) == 0
}

// ---------------------------------------------------------------------------
// Version parsing.

type pepVersionParser struct {
	v       string
	i       int
	version pepVersion
}

var errPepWildcardNotTrailing = errors.New("wildcards in versions must be at the end")

// parsePepVersionPattern parses a version that may end in `.*`.
func parsePepVersionPattern(input string) (pepVersion, bool, error) {
	p := &pepVersionParser{v: input}
	p.bumpWhile(isASCIISpace)
	p.bumpIf("v")
	first, ok, err := p.number()
	if err != nil {
		return pepVersion{}, false, err
	}
	if !ok {
		return pepVersion{}, false, errors.New(
			"expected version to start with a number, but no leading ASCII digits were found")
	}
	if p.bumpIf("!") {
		p.version.epoch = first
		first, ok, err = p.number()
		if err != nil {
			return pepVersion{}, false, err
		}
		if !ok {
			return pepVersion{}, false, errors.New(
				"expected version to have a non-empty release component after an epoch, " +
					"but no ASCII digits after the epoch were found")
		}
	}
	p.version.release = append(p.version.release, first)
	for p.bumpIf(".") {
		n, ok, err := p.number()
		if err != nil {
			return pepVersion{}, false, err
		}
		if !ok {
			p.i--
			break
		}
		p.version.release = append(p.version.release, n)
	}
	if p.bumpIf(".*") {
		if !p.done() {
			return pepVersion{}, false, errPepWildcardNotTrailing
		}
		return p.version, true, nil
	}
	if err := p.pre(); err != nil {
		return pepVersion{}, false, err
	}
	if err := p.post(); err != nil {
		return pepVersion{}, false, err
	}
	if err := p.dev(); err != nil {
		return pepVersion{}, false, err
	}
	if err := p.local(); err != nil {
		return pepVersion{}, false, err
	}
	p.bumpWhile(isASCIISpace)
	if !p.done() {
		return pepVersion{}, false, fmt.Errorf(
			"after parsing `%s`, found `%s`, which is not part of a valid version", p.v[:p.i], p.v[p.i:])
	}
	return p.version, false, nil
}

func isASCIISpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

func isPepSeparator(b byte) bool { return b == '.' || b == '_' || b == '-' }

func (p *pepVersionParser) done() bool { return p.i >= len(p.v) }

func (p *pepVersionParser) bumpWhile(pred func(byte) bool) string {
	start := p.i
	for !p.done() && pred(p.v[p.i]) {
		p.i++
	}
	return p.v[start:p.i]
}

func (p *pepVersionParser) bumpIf(s string) bool {
	if len(p.v)-p.i >= len(s) && strings.EqualFold(p.v[p.i:p.i+len(s)], s) {
		p.i += len(s)
		return true
	}
	return false
}

func (p *pepVersionParser) bumpSeparator() (byte, bool) {
	if !p.done() && isPepSeparator(p.v[p.i]) {
		p.i++
		return p.v[p.i-1], true
	}
	return 0, false
}

func (p *pepVersionParser) bumpSpelling(spellings []string) int {
	for index, spelling := range spellings {
		if p.bumpIf(spelling) {
			return index
		}
	}
	return -1
}

func (p *pepVersionParser) number() (uint64, bool, error) {
	digits := p.bumpWhile(isASCIIDigit)
	if digits == "" {
		return 0, false, nil
	}
	n, err := strconv.ParseUint(digits, 10, 64)
	if err != nil || n == ^uint64(0) {
		return 0, false, fmt.Errorf(
			"expected number less than or equal to %d, but number found in %q exceeds it",
			^uint64(0)-1, digits)
	}
	return n, true, nil
}

func (p *pepVersionParser) numberOrZero() (uint64, error) {
	n, _, err := p.number()
	return n, err
}

func (p *pepVersionParser) pre() error {
	old := p.i
	p.bumpSeparator()
	index := p.bumpSpelling([]string{"alpha", "beta", "preview", "pre", "rc", "a", "b", "c"})
	if index < 0 {
		p.i = old
		return nil
	}
	kinds := []pepPrereleaseKind{pepAlpha, pepBeta, pepRc, pepRc, pepRc, pepAlpha, pepBeta, pepRc}
	p.bumpSeparator()
	n, err := p.numberOrZero()
	if err != nil {
		return err
	}
	p.version.hasPre, p.version.preKind, p.version.preNum = true, kinds[index], n
	return nil
}

func (p *pepVersionParser) post() error {
	old := p.i
	if p.bumpIf("-") {
		n, ok, err := p.number()
		if err != nil {
			return err
		}
		if ok {
			p.version.post = &n
			return nil
		}
		p.i = old
	}
	p.bumpSeparator()
	if p.bumpSpelling([]string{"post", "rev", "r"}) < 0 {
		p.i = old
		return nil
	}
	p.bumpSeparator()
	n, err := p.numberOrZero()
	if err != nil {
		return err
	}
	p.version.post = &n
	return nil
}

func (p *pepVersionParser) dev() error {
	old := p.i
	p.bumpSeparator()
	if !p.bumpIf("dev") {
		p.i = old
		return nil
	}
	p.bumpSeparator()
	n, err := p.numberOrZero()
	if err != nil {
		return err
	}
	p.version.dev = &n
	return nil
}

func (p *pepVersionParser) local() error {
	if !p.bumpIf("+") {
		return nil
	}
	precursor := byte('+')
	for {
		segment := p.bumpWhile(func(b byte) bool {
			return isASCIIDigit(b) || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
		})
		if segment == "" {
			return fmt.Errorf("found a `%c` indicating the start of a local component in a version, "+
				"but did not find any alphanumeric ASCII segment following the `%c`", precursor, precursor)
		}
		if n, err := strconv.ParseUint(segment, 10, 64); err == nil && strings.IndexFunc(segment, func(r rune) bool { return r < '0' || r > '9' }) < 0 {
			p.version.local = append(p.version.local, pepLocalSegment{numeric: true, number: n})
		} else {
			p.version.local = append(p.version.local, pepLocalSegment{text: strings.ToLower(segment)})
		}
		separator, ok := p.bumpSeparator()
		if !ok {
			return nil
		}
		precursor = separator
	}
}

// ---------------------------------------------------------------------------
// Specifiers.

type pepOperator int

const (
	pepEqual pepOperator = iota
	pepEqualStar
	pepExactEqual
	pepNotEqual
	pepNotEqualStar
	pepTildeEqual
	pepLessThan
	pepLessThanEqual
	pepGreaterThan
	pepGreaterThanEqual
)

func (o pepOperator) String() string {
	return [...]string{"==", "==", "===", "!=", "!=", "~=", "<", "<=", ">", ">="}[o]
}

type pepSpecifier struct {
	operator pepOperator
	version  pepVersion
}

func (s pepSpecifier) String() string {
	if s.operator == pepEqualStar || s.operator == pepNotEqualStar {
		return fmt.Sprintf("%s%s.*", s.operator, s.version)
	}
	return fmt.Sprintf("%s%s", s.operator, s.version)
}

func newPepSpecifier(operator pepOperator, version pepVersion, wildcard bool) (pepSpecifier, error) {
	if wildcard {
		switch operator {
		case pepEqual:
			operator = pepEqualStar
		case pepNotEqual:
			operator = pepNotEqualStar
		default:
			return pepSpecifier{}, fmt.Errorf(
				"Operator %s cannot be used with a wildcard version specifier", operator)
		}
	}
	if len(version.local) != 0 {
		switch operator {
		case pepGreaterThan, pepGreaterThanEqual, pepLessThan, pepLessThanEqual,
			pepTildeEqual, pepEqualStar, pepNotEqualStar:
			return pepSpecifier{}, fmt.Errorf(
				"Operator %s is incompatible with versions containing non-empty local segments (`+%s`)",
				operator, version.localString())
		}
	}
	if operator == pepTildeEqual && len(version.release) < 2 {
		return pepSpecifier{}, errors.New(
			"The ~= operator requires at least two segments in the release version")
	}
	return pepSpecifier{operator: operator, version: version}, nil
}

func parsePepSpecifier(spec string) (pepSpecifier, error) {
	rest := strings.TrimLeftFunc(spec, unicode.IsSpace)
	opEnd := 0
	for opEnd < len(rest) && strings.IndexByte("=!~<>", rest[opEnd]) >= 0 {
		opEnd++
	}
	nextToken := func(s string) (string, string) {
		s = strings.TrimLeftFunc(s, unicode.IsSpace)
		end := strings.IndexFunc(s, unicode.IsSpace)
		if end < 0 {
			end = len(s)
		}
		return s[:end], s[end:]
	}
	if opEnd == 0 {
		token, _ := nextToken(rest)
		message := "Unexpected end of version specifier, expected operator"
		if version, wildcard, err := parsePepVersionPattern(token); err == nil {
			if suggestion, err := newPepSpecifier(pepEqual, version, wildcard); err == nil {
				message += fmt.Sprintf(". Did you mean `%s`?", suggestion)
			}
		}
		return pepSpecifier{}, errors.New(message)
	}
	operators := map[string]pepOperator{
		"==": pepEqual, "===": pepExactEqual, "!=": pepNotEqual, "~=": pepTildeEqual,
		"<": pepLessThan, "<=": pepLessThanEqual, ">": pepGreaterThan, ">=": pepGreaterThanEqual,
	}
	operator, ok := operators[rest[:opEnd]]
	if !ok {
		return pepSpecifier{}, fmt.Errorf(
			"no such comparison operator %s, must be one of ~= == != <= >= < > ===", rustDebugString(rest[:opEnd]))
	}
	token, rest := nextToken(rest[opEnd:])
	if token == "" {
		return pepSpecifier{}, errors.New("Unexpected end of version specifier, expected version")
	}
	version, wildcard, err := parsePepVersionPattern(token)
	if err != nil {
		return pepSpecifier{}, err
	}
	specifier, err := newPepSpecifier(operator, version, wildcard)
	if err != nil {
		return pepSpecifier{}, err
	}
	if trailing := strings.TrimLeftFunc(rest, unicode.IsSpace); trailing != "" {
		return pepSpecifier{}, fmt.Errorf("Trailing `%s` is not allowed", trailing)
	}
	return specifier, nil
}

type pepSpecifiers []pepSpecifier

// parsePepSpecifiers parses a comma-separated specifier set such as
// `>=3.11,<3.14`. The error reads like uv-pep440's, with the offending
// specifier underlined.
func parsePepSpecifiers(spec string) (pepSpecifiers, error) {
	if spec == "" {
		return nil, nil
	}
	var out pepSpecifiers
	start := 0
	for _, part := range strings.Split(spec, ",") {
		specifier, err := parsePepSpecifier(part)
		if err != nil {
			return nil, fmt.Errorf("Failed to parse version: %s:\n%s\n%s%s\n",
				err, spec,
				strings.Repeat(" ", utf8.RuneCountInString(spec[:start])),
				strings.Repeat("^", utf8.RuneCountInString(part)))
		}
		out = append(out, specifier)
		start += len(part) + 1
	}
	return out, nil
}

func (s pepSpecifiers) contains(version pepVersion) bool {
	for _, specifier := range s {
		if !specifier.contains(version) {
			return false
		}
	}
	return true
}

func pepReleasePrefixMatches(prefix, release []uint64) bool {
	for i, n := range prefix {
		var other uint64
		if i < len(release) {
			other = release[i]
		}
		if n != other {
			return false
		}
	}
	return true
}

func (s pepSpecifier) contains(version pepVersion) bool {
	this := s.version
	other := version
	if len(this.local) == 0 && len(other.local) != 0 {
		other.local = nil
	}
	switch s.operator {
	case pepEqual:
		return other.compare(this) == 0
	case pepEqualStar:
		return this.epoch == other.epoch && pepReleasePrefixMatches(this.release, other.release)
	case pepExactEqual:
		return this.compare(version) == 0
	case pepNotEqual:
		return other.compare(this) != 0
	case pepNotEqualStar:
		return this.epoch != other.epoch || !pepReleasePrefixMatches(this.release, other.release)
	case pepTildeEqual:
		if this.epoch != other.epoch {
			return false
		}
		prefix := this.release[:len(this.release)-1]
		for i := 0; i < min(len(prefix), len(other.release)); i++ {
			if prefix[i] != other.release[i] {
				return false
			}
		}
		return other.compare(this) >= 0
	case pepGreaterThan:
		if other.epoch > this.epoch {
			return true
		}
		if this.post == nil && other.post != nil && other.withoutPostAndDevEquals(this) {
			return false
		}
		return other.compare(this) > 0
	case pepGreaterThanEqual:
		return other.compare(this) >= 0
	case pepLessThan:
		if other.epoch < this.epoch {
			return true
		}
		if !this.anyPrerelease() && other.anyPrerelease() {
			zero := uint64(0)
			floor := this
			floor.dev = &zero
			if other.compare(floor) >= 0 {
				return false
			}
		}
		return other.compare(this) < 0
	case pepLessThanEqual:
		return other.compare(this) <= 0
	}
	return false
}
