package util_test

import (
	"testing"

	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/stretchr/testify/assert"
)

func TestIsYamlComment(t *testing.T) {
	cases := []struct {
		input    string
		expected bool
	}{
		{"not a comment", false},
		{"#comment", true},
		{" #comment with space", true},
		{"not comment #comment", false},
	}
	for i, c := range cases {
		got := util.IsYamlComment(c.input)
		assert.Equal(t, c.expected, got, "case: %v", i)
	}
}

func TestFindFirstNotSpaceIndex(t *testing.T) {
	cases := []struct {
		input    string
		expected int
	}{
		{"a string", 0},
		{" string with space", 1},
		{"   string with 3 spqce", 3},
		{"\n\tstring with 3 spqce", 2},
		{"\v\f\rstring with 3 spqce", 3},
	}

	for i, c := range cases {
		got := util.FindFirstNotSpaceIndex(c.input)
		assert.Equal(t, c.expected, got, "case: %v", i)
	}

}
