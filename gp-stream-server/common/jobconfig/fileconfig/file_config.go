package fileconfig

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

var (
	errMissingURL        = errors.New("Missing file URL")
	errMissingInputValue = errors.New("Missing FILE.INPUT.VALUE")
	errWrongURL          = errors.New("URL must begin with file://")
	errCSVNotSupported   = errors.New("CSV is not supported with META")
)

const (
	fileUrlPrefix = "file://"
)

// ConfigFileSource contains source url prefixed with file://
type ConfigFileSource struct {
	Url string `yaml:"URL"`
}

// GetFilePath returns the real file path by remove prefix
func (cfs *ConfigFileSource) GetFilePath() string {
	return cfs.Url[len(fileUrlPrefix):]
}

// GetInput gets ConfigInput, part of ConfigContainer
func (c *Config) GetInput() *shared.ConfigInput {
	return &shared.ConfigInput{
		Filter:     c.Input.Filter,
		ErrorLimit: c.Input.ErrorLimit,
	}
}

// GetOutput gets ConfigOutput, part of ConfigContainer
func (c *Config) GetOutput() *shared.ConfigOutput {
	return &c.Output
}

// GetMetadata gets ConfigMetadata, part of ConfigContainer
func (c *Config) GetMetadata() *shared.ConfigMetadata {
	return &c.Metadata
}

// GetSchedule gets ConfigSchedule, part of ConfigContainer
func (c *Config) GetSchedule() *shared.ConfigSchedule {
	return &c.Schedule
}

// ConfigInput is config input file
type ConfigInput struct {
	Content    shared.SourceDataFormatter
	Meta       shared.SourceDataFormatter
	Filter     string
	ErrorLimit shared.ErrorLimit
}

// Config is the internal struct for job config
type Config struct {
	DBConnection shared.GreenplumConnection
	Source       ConfigFileSource
	Input        ConfigInput
	Output       shared.ConfigOutput
	Metadata     shared.ConfigMetadata
	Schedule     shared.ConfigSchedule
}

// ParseConfig parse byte string and construct job config
func ParseConfig(data []byte) (*Config, error) {
	v2, err := ParseFileConfigV2(data)
	if err != nil {
		return nil, err
	}
	cfg, err := BuildConfigFromV2(v2)
	if err != nil {
		return nil, err
	}
	err = cfg.Schedule.Validate()
	if err != nil {
		return nil, err
	}
	return cfg, nil
	// FIXME(lack of Validate() without kafka portion)
}

// GetConfigKey gets unique job key
func (config *Config) GetConfigKey() string {
	hasher := md5.New()
	_, _ = hasher.Write([]byte(config.DBConnection.Database))
	_, _ = hasher.Write([]byte(config.Metadata.Schema))
	_, _ = hasher.Write([]byte(config.Output.Table))
	_, _ = hasher.Write([]byte(config.Source.Url))
	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}

// Validate checks for incorrect config values
func (config *Config) Validate() error {
	if config.Source.Url == "" {
		// Shouldn't happen, catch by validateNode
		return errMissingURL
	}

	if !strings.HasPrefix(config.Source.Url, fileUrlPrefix) {
		return errWrongURL
	}

	port := config.DBConnection.Port
	if port <= 0 || port >= 65536 {
		return errors.New("Invalid config parameter 'Port'")
	}

	return nil
}
