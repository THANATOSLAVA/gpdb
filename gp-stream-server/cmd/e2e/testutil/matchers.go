package testutil

import (
	"fmt"
	"regexp"
	"strings"
)

// Matcher describes a single rule to match output line
type Matcher struct {
	Pattern  string
	Expected int
}

// MultiMatcher matches output lines one by one
type MultiMatcher struct {
	matchers []*regexp.Regexp
	matched  []int
	expected []int
	message  string
	content  []string
}

// NewMultiMatcher creates a MultiMatcher instance
func NewMultiMatcher(m []Matcher) *MultiMatcher {
	matchers := make([]*regexp.Regexp, len(m))
	expected := make([]int, len(m))
	for i, p := range m {
		matchers[i] = regexp.MustCompile(p.Pattern)
		expected[i] = p.Expected
	}
	return &MultiMatcher{
		matchers: matchers,
		matched:  make([]int, len(m)),
		expected: expected,
	}
}

// Message returns unexpected matches
func (mm *MultiMatcher) Message() string {
	return mm.message
}

// Matched returns matched counter
func (mm *MultiMatcher) Matched() []int {
	return mm.matched
}

// Content returns matched counter
func (mm *MultiMatcher) Content() string {
	return strings.Join(mm.content, "\n")
}

// ProcessString tries to match a string with each matcher,
// increase counter if matched.
func (mm *MultiMatcher) ProcessString(line string) {
	mm.content = append(mm.content, line)
	for i, m := range mm.matchers {
		if m.MatchString(line) {
			mm.matched[i]++
			if mm.matched[i] > mm.expected[i] {
				mm.message = fmt.Sprintf("Unexpected '%s', matched %d, expected %d",
					m.String(), mm.matched[i], mm.expected[i])
			}
			return
		}
	}
}

// AllMatched returns true when all patterns are matched the expected times.
func (mm *MultiMatcher) AllMatched() bool {
	for i, c := range mm.matched {
		if c < mm.expected[i] {
			return false
		}
	}
	return true
}

func (mm *MultiMatcher) MatchAll(output <-chan string) bool {
	for line := range output {
		mm.ProcessString(line)
		if mm.AllMatched() {
			return true
		}
	}
	return false
}
