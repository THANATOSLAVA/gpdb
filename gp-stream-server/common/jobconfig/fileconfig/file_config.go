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
	fileURLPrefix = "file://"
)

// Config is the internal struct for job config
type Config struct {
	DBConnection shared.GreenplumConnection
	Source       ConfigFileSource
	Input        ConfigInput
	Output       shared.ConfigOutput
	Metadata     shared.ConfigMetadata
	Task         ConfigTask
	Schedule     shared.ConfigSchedule
}

// ConfigFileSource contains source url prefixed with file://
type ConfigFileSource struct {
	URL string `yaml:"URL"`
}

// GetFilePath returns the real file path by remove prefix
func (cfs *ConfigFileSource) GetFilePath() string {
	return cfs.URL[len(fileURLPrefix):]
}

// GetInput gets ConfigInput, part of ConfigContainer
func (c *Config) GetInput() *shared.ConfigInput {
	return &shared.ConfigInput{
		Filter:     c.Input.Filter,
		ErrorLimit: c.Input.ErrorLimit,
	}
}

// GetErrLimit returns  error limit string
func (c *Config) GetErrLimit() string {
	return c.Input.ErrorLimit.String()
}

// GetFilter returns filter string
func (c *Config) GetFilter() string {
	return c.Input.Filter
}

// GetOutput gets ConfigOutput, part of ConfigContainer
func (c *Config) GetOutput() *shared.ConfigOutput {
	return &c.Output
}

// GetOutputs returns ConfigOutput for file config
func (c *Config) GetOutputs() []*shared.ConfigOutput {
	outputs := []*shared.ConfigOutput{&c.Output}
	return outputs
}

// GetMetadata gets ConfigMetadata, part of ConfigContainer
func (c *Config) GetMetadata() *shared.ConfigMetadata {
	return &c.Metadata
}

// GetMetaSchema  returns work schema
func (c *Config) GetMetaSchema() string {
	return c.Metadata.Schema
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
	cfg.Standardize()
	err = cfg.Validate()
	if err != nil {
		return nil, err
	}
	return cfg, nil
}

// GetConfigKey gets unique job key
func (c *Config) GetConfigKey() string {
	hasher := md5.New()
	_, _ = hasher.Write([]byte(c.DBConnection.Database))
	_, _ = hasher.Write([]byte(c.Metadata.Schema))
	_, _ = hasher.Write([]byte(c.Output.Table))
	_, _ = hasher.Write([]byte(c.Source.URL))
	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}

// GetConfigKeyByID returns unique config key by output ID
func (c *Config) GetConfigKeyByID(id int) string {
	outputs := c.GetOutputs()
	if id < 0 || id >= len(outputs) {
		return ""
	}
	output := outputs[id]
	hasher := md5.New()
	_, _ = hasher.Write([]byte(c.DBConnection.Database))
	_, _ = hasher.Write([]byte(c.Metadata.Schema))
	_, _ = hasher.Write([]byte(output.Table))
	_, _ = hasher.Write([]byte(c.Source.URL))
	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}

// Standardize converts elements in the config to the standard config items. e.g.: Make string enums to lower cases.
func (c *Config) Standardize() {
	c.Output.Mode = strings.ToLower(c.Output.Mode)
}

// Validate checks for incorrect config values
func (c *Config) Validate() error {
	if c.Source.URL == "" {
		// Shouldn't happen, catch by validateNode
		return errMissingURL
	}

	if !strings.HasPrefix(c.Source.URL, fileURLPrefix) {
		return errWrongURL
	}

	port := c.DBConnection.Port
	if port <= 0 || port >= 65536 {
		return errors.New("Invalid config parameter 'Port'")
	}

	err := c.Output.Validate()
	if err != nil {
		return err
	}
	return nil
}

// ConfigTask is config task before job start and after job finished
type ConfigTask struct {
	PrepareSQL  string `yaml:"PREPARE_SQL" default:"NULL"`
	TeardownSQL string `yaml:"TEARDOWN_SQL" default:"NULL"`
}

// GetPrepareStatement returns prepare SQL statement before job start
func (c *Config) GetPrepareStatement() string {
	return c.Task.PrepareSQL
}

// GetTeardownStatement returns teardown SQL statement after job finished
func (c *Config) GetTeardownStatement() string {
	return c.Task.TeardownSQL
}
