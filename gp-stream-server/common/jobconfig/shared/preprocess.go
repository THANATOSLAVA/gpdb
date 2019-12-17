package shared

// preprocess the config file before config parsing.

import (
	"bufio"
	"bytes"
	"regexp"
	"strings"
	"unicode"
)

const (
	mappingKey            = "MAPPING:"
	mappingName           = "- NAME: "
	mappingExpression     = "  EXPRESSION: "
	regexpMatch           = "- +NAME"
	delemiter             = ":"
	yamlCommentIdentifier = "#"
)

// find first not white space index
func findFirstNotSpaceIndex(input string) int {
	return strings.IndexFunc(input, func(c rune) bool {
		return !unicode.IsSpace(c)
	})
}

// ConvertConfigMapping converts origin mapping content to gpss mapping style content which is compatible with gpload mapping condfig.
// if there is no mapping content in origin data, nothing will be changed.
// the algorithm is
// 1. scan every line from source
// 2. try push to mapping field
// 3. translate mapping data
// 4. combine all other fields with mapping field
func ConvertConfigMapping(input []byte) (got []byte, err error) {
	j := newJobYamlContent(input)
	err = j.disassemble()
	if err != nil {
		return
	}
	strs := j.assemble()
	got = []byte(strings.Join(strs, "\n"))
	return
}

func newJobYamlContent(content []byte) *jobYamlContent {
	return &jobYamlContent{
		rawData: content,
		pre:     make([]string, 0),
		mapping: make([]string, 0),
		after:   make([]string, 0),
	}
}

type jobYamlContent struct {
	rawData    []byte
	pre        []string
	hasMapping bool
	mapping    []string
	after      []string
}

func (j *jobYamlContent) disassemble() (err error) {
	scanner := bufio.NewScanner(bytes.NewBuffer(j.rawData))
	var mapBuf = newMapping()
	for scanner.Scan() {
		line := scanner.Text()
		if !mapBuf.tryPush(line) {
			if j.hasMapping {
				j.after = append(j.after, line)
			} else {
				j.pre = append(j.pre, line)
			}
		} else {
			j.hasMapping = true
		}
	}
	j.mapping = mapBuf.getData()
	err = scanner.Err()
	return err
}

func (j *jobYamlContent) assemble() []string {
	return assembleStrings(j.pre, j.mapping, j.after)
}

func assembleStrings(sets ...[]string) []string {
	var buf = make([]string, 0)
	for _, set := range sets {
		buf = append(buf, set...)
	}
	return buf
}

func newMapping() *mapping {
	return &mapping{
		data: make([]string, 0),
	}
}

type mapping struct {
	header     string
	data       []string
	isBegin    bool
	beginIndex int
	isEnd      bool
}

func (m *mapping) tryPush(input string) bool {
	if m.isEnd {
		return false
	}
	if m.isBegin {
		if m.isBelongsTo(input) {
			m.data = append(m.data, input)
			return true
		}
		m.isEnd = true
		return false
	}
	index, ok := findMapping(input)
	if !ok {
		return false

	}
	m.isBegin = true
	m.beginIndex = index
	m.header = input
	return true
}

// isBelongsTo the mapping field
func (m *mapping) isBelongsTo(input string) bool {
	if isYamlComment(input) {
		return true
	}
	index := findFirstNotSpaceIndex(input)
	if index < 0 {
		return false
	}
	return index > m.beginIndex
}

// find the mapping field
func findMapping(input string) (index int, ok bool) {
	firstIndex := findFirstNotSpaceIndex(input)
	if firstIndex < 0 {
		return
	}
	index = strings.Index(input, mappingKey)
	ok = index == firstIndex
	return
}

// return the data after processing
func (m *mapping) getData() []string {
	if "" == m.header {
		return nil
	}
	if len(m.data) == 0 {
		return []string{m.header}
	}
	if isGood(m.data[0]) {
		return append([]string{m.header}, m.data...)
	}
	return append([]string{m.header}, m.translate()...)
}

// if has regexp expression [- +Name]
func isGood(input string) bool {
	ok, err := regexp.MatchString(regexpMatch, input)
	if err != nil {
		return false
	}
	return ok
}

func (m *mapping) translate() []string {
	var buf = make([]string, 0) // len(buf) >= len(m.data)
	for _, v := range m.data {
		buf = append(buf, m.transLine(v)...)
	}
	return buf
}

// [space]'"key"' : value
func (m *mapping) transLine(input string) []string {
	if isYamlComment(input) {
		return []string{input}
	}
	key, value, ok := m.fetchKeyValue(input)
	if !ok {
		return []string{input}
	}
	return m.combine(key, value)
}

func isYamlComment(input string) bool {
	firstIndex := findFirstNotSpaceIndex(input)
	if firstIndex < 0 {
		return false
	}
	return strings.HasPrefix(input[firstIndex:], yamlCommentIdentifier)
}

func (m *mapping) fetchKeyValue(line string) (key, value string, ok bool) {
	var firstNotWhiteSpaceIndex, deIndex int
	// first not white space not found
	if firstNotWhiteSpaceIndex = findFirstNotSpaceIndex(line); firstNotWhiteSpaceIndex < 0 {
		return
	}
	// delemiter ":" not found or is the end
	if deIndex = strings.Index(line, delemiter); deIndex < 0 || deIndex == len(line)-1 {
		return
	}
	// key and value of line
	rawKey := line[firstNotWhiteSpaceIndex:deIndex]
	key = strings.Trim(rawKey, `"'`)
	rawValue := line[deIndex+1:]
	value = strings.TrimPrefix(rawValue, " ")
	ok = true
	return
}

// combine to Name Expression style
func (m *mapping) combine(key, value string) []string {
	var spaces = strings.Repeat(" ", m.beginIndex+1)
	var result = make([]string, 2)
	result[0] = spaces + mappingName + key
	result[1] = spaces + mappingExpression + value
	return result
}
