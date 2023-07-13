package fileconfig

import "github.com/pkg/errors"

const (
	fileURLPrefix = "file://"
)

var (
	errWrongURL = errors.New("URL must begin with file://")
)

// ConfigTask is config task before job start and after job finished
type ConfigTask struct {
	PrepareSQL  string `yaml:"PREPARE_SQL" default:"NULL"`
	TeardownSQL string `yaml:"TEARDOWN_SQL" default:"NULL"`
}
