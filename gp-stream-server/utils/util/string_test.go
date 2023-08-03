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

func TestIntersectStrings(t *testing.T) {
	case0 := []string{}
	case1 := []string{"a"}
	case2 := []string{"a", "b"}
	case3 := []string{"a", "b", "c"}
	case4 := []string{"d"}

	cases := []struct {
		input1   []string
		input2   []string
		expected []string
	}{
		{case2, case0, case0},
		{case2, case1, case1},
		{case3, case0, case0},
		{case3, case1, case1},
		{case3, case2, case2},
		{case1, case4, case0},
	}

	for i, c := range cases {
		got := util.IntersectStrings(c.input1, c.input2)
		assert.Equal(t, c.expected, got, "case: %v", i)
	}
}

func TestDiffStrings(t *testing.T) {
	case0 := []string{}
	case1 := []string{"a"}
	case2 := []string{"a", "b"}
	case3 := []string{"a", "b", "c"}
	case4 := []string{"b"}
	case5 := []string{"c"}
	case6 := []string{"b", "c"}

	cases := []struct {
		input1   []string
		input2   []string
		expected []string
	}{
		// size of input1 > size of input2
		{case1, case0, case1},
		{case2, case1, case4},
		{case2, case4, case1},
		{case3, case2, case5},
		{case3, case6, case1},
		// size of input1 <= size of input2
		{case0, case3, case0},
		{case1, case2, case0},
		{case2, case6, case1},
	}

	for i, c := range cases {
		got := util.DiffStrings(c.input1, c.input2)
		assert.Equal(t, c.expected, got, "case: %v", i)
	}
}
