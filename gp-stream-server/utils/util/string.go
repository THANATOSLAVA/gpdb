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

// Difference of arrays
func DiffStrings(slice1, slice2 []string) []string {
	m := make(map[string]int)
	nn := make([]string, 0)
	inter := IntersectStrings(slice1, slice2)
	for _, v := range inter {
		m[v]++
	}

	for _, value := range slice1 {
		times, _ := m[value]
		if times == 0 {
			nn = append(nn, value)
		}
	}
	return nn
}

// Intersection of arrays
func IntersectStrings(slice1, slice2 []string) []string {
	m := make(map[string]int)
	nn := make([]string, 0)
	for _, v := range slice1 {
		m[v]++
	}

	for _, v := range slice2 {
		times, _ := m[v]
		if times == 1 {
			nn = append(nn, v)
		}
	}
	return nn
}
