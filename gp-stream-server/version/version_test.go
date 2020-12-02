package version_test

import (
	"testing"

	"github.com/pivotal/gp-stream-server/version"
)

func getBuildTagWrapper(str string) string {
	defer func() {
		_ = recover()
	}()
	version.Version = str
	return version.GetBuildTag()
}

func TestGetVersionTag(t *testing.T) {
	table := []struct {
		versionstr string
		expected   string
	}{
		{"1.5.0-dev-1a9a8f0", "1.5.0"},
		{"1.5.0", "1.5.0"},
		{"1.5.0-rc0-dev-d81d9a02", "1.5.0"},
		{"1.5.0-rc0", "1.5.0"},
		{"", ""},
	}
	for _, c := range table {
		result := getBuildTagWrapper(c.versionstr)
		if result != c.expected {
			if result == "" {
				t.Errorf("expected %s, but GetBuildTag panic", c.expected)
			} else {
				t.Errorf("expected %s, got %s", c.expected, result)
			}
		}
	}
}
