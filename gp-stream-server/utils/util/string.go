package util

import (
	"strings"
	"unicode"
)

// special string definition
const (
	YamlCommentIdentifier = "#"
	EOL                   = "\n"
)

// FindFirstNotSpaceIndex returns the first not space index in a string.
func FindFirstNotSpaceIndex(input string) int {
	return strings.IndexFunc(input, func(c rune) bool {
		return !unicode.IsSpace(c)
	})
}

// IsYamlComment judges if input is a valid yaml comment or not.
func IsYamlComment(input string) bool {
	firstIndex := FindFirstNotSpaceIndex(input)
	if firstIndex < 0 {
		return false
	}
	return strings.HasPrefix(input[firstIndex:], YamlCommentIdentifier)
}
