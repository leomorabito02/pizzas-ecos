package sanitizer

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	multiSpaceRe = regexp.MustCompile(`\s+`)
	htmlTagRe    = regexp.MustCompile(`<[^>]*>`)
)

// Text trims whitespace, strips ASCII/Unicode control characters, removes HTML tags, and collapses spaces.
func Text(input string) string {
	cleaned := stripControlChars(input)
	cleaned = htmlTagRe.ReplaceAllString(cleaned, "")
	cleaned = multiSpaceRe.ReplaceAllString(cleaned, " ")
	return strings.TrimSpace(cleaned)
}

// Username trims whitespace and strips control characters without altering case-sensitive user identifiers.
func Username(input string) string {
	cleaned := stripControlChars(input)
	return strings.TrimSpace(cleaned)
}

// Enum trims, strips control chars, and lowercases an enum string for allowlist matching.
func Enum(input string) string {
	cleaned := stripControlChars(input)
	return strings.ToLower(strings.TrimSpace(cleaned))
}

func stripControlChars(input string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, input)
}
