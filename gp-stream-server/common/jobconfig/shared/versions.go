package shared

import (
	"strings"

	"gopkg.in/yaml.v2"
)

type Version int

const (
	VersionUnknown Version = 0
	Version1       Version = 1
	Version2       Version = 2
	Version3       Version = 3
)

func (v Version) String() string {
	switch v {
	case Version1:
		return "1"
	case Version2:
		return "2"
	case Version3:
		return "3"
	default:
		return "unknown"
	}
}

func DetectVersion(content string) (Version, error) {
	var detector struct {
		Version string `yaml:"version"`
	}
	content = strings.ToLower(content)
	if err := yaml.Unmarshal([]byte(content), &detector); err != nil {
		return VersionUnknown, err
	}
	switch detector.Version {
	case "":
		// version 1 has no version field
		return Version1, nil
	case "2":
		return Version2, nil
	case "v3":
		return Version3, nil
	default:
		return VersionUnknown, nil
	}
}
