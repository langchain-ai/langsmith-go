package mda

// Port of crates/mda/src/naming.rs.

import (
	"fmt"
	"strings"
)

// maxAgentIDLength caps Agent Platform IDs at a DNS label so a hostname can
// carry them.
const maxAgentIDLength = 63

// NormalizeName normalizes a name to lowercase ASCII words separated by single
// hyphens.
func NormalizeName(value string) (string, error) {
	normalized := CanonicalName(value)
	if normalized == "" {
		return "", fmt.Errorf("name must contain at least one ASCII letter or digit")
	}
	if legacyDeploymentName(value) != normalized {
		return "", fmt.Errorf("name %s is ambiguous after normalization; use %s explicitly", rustDebug(value), rustDebug(normalized))
	}
	return normalized, nil
}

// ValidateAgentID validates an Agent Platform agent ID: 1-63 lowercase ASCII
// letters, digits, or hyphens, starting with a letter and ending with a letter
// or digit.
func ValidateAgentID(value string) error {
	valid := value != "" && len(value) <= maxAgentIDLength &&
		isLowerASCII(value[0]) &&
		(isLowerASCII(value[len(value)-1]) || isASCIIDigit(value[len(value)-1]))
	for i := 0; valid && i < len(value); i++ {
		b := value[i]
		valid = isLowerASCII(b) || isASCIIDigit(b) || b == '-'
	}
	if !valid {
		return fmt.Errorf("agent ID %s must be 1-%d lowercase letters, digits, or hyphens, start with a letter, and end with a letter or digit", rustDebug(value), maxAgentIDLength)
	}
	return nil
}

// CanonicalName returns the lowercase ASCII letters and digits of value joined
// by single dashes.
func CanonicalName(value string) string {
	var out strings.Builder
	previousWasDash := false
	for _, ch := range value {
		switch {
		case ch < 0x80 && (isASCIILetter(byte(ch)) || isASCIIDigit(byte(ch))):
			out.WriteRune(toLowerASCII(ch))
			previousWasDash = false
		case out.Len() > 0 && !previousWasDash:
			out.WriteByte('-')
			previousWasDash = true
		}
	}
	return strings.TrimSuffix(out.String(), "-")
}

func legacyDeploymentName(value string) string {
	var out strings.Builder
	previousWasDash := false
	for _, ch := range strings.ToLower(value) {
		switch {
		case ch < 0x80 && (isLowerASCII(byte(ch)) || isASCIIDigit(byte(ch))):
			out.WriteRune(ch)
			previousWasDash = false
		case ch == '-' || !previousWasDash:
			out.WriteByte('-')
			previousWasDash = true
		}
	}
	return strings.Trim(out.String(), "-")
}

func isLowerASCII(b byte) bool  { return b >= 'a' && b <= 'z' }
func isASCIIDigit(b byte) bool  { return b >= '0' && b <= '9' }
func isASCIILetter(b byte) bool { return isLowerASCII(b) || (b >= 'A' && b <= 'Z') }
func toLowerASCII(r rune) rune {
	if r >= 'A' && r <= 'Z' {
		return r + ('a' - 'A')
	}
	return r
}

// rustDebug quotes s the way Rust's `{:?}` does for the strings this package
// prints, so messages match the Rust CLI.
func rustDebug(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
