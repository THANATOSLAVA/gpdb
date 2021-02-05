package testhelper

import (
	"regexp"
	"strings"
)

type SubstringMatcher struct {
	SubString string
}

func (m *SubstringMatcher) Matches(x interface{}) bool {
	str, ok := x.(string)
	if !ok {
		return false
	}
	return strings.Contains(str, m.SubString)
}

// String describes what the matcher matches.
func (m *SubstringMatcher) String() string {
	return m.SubString
}

type RegexMatcher struct {
	Re  string
	err error
}

func (m *RegexMatcher) Matches(x interface{}) bool {
	str, ok := x.(string)
	if !ok {
		return false
	}
	matched := false
	matched, m.err = regexp.MatchString(m.Re, str)
	return matched
}

// String describes what the matcher matches.
func (m *RegexMatcher) String() string {
	str := m.Re
	if m.err != nil {
		str += "\n" + m.err.Error()
	}
	return str
}
