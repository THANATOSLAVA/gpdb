package s3config

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

var (
	errMissingURL        = errors.New("Missing S3 URL")
	errMissingInputValue = errors.New("Missing Config.Input.Content")
	errWrongURL          = errors.New("URL must begin with s3://")
)

const (
	s3URLPrefix = "s3://"
)

// ConfigS3Source contains source url prefixed with s3://
type ConfigS3Source struct {
	URL string `yaml:"URL"`
}

// GetS3Path returns the real s3 path
func (cfs *ConfigS3Source) GetS3Path() string {
	return cfs.URL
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

// GetOutputs returns ConfigOutput for s3 config
func (c *Config) GetOutputs() []*shared.ConfigOutput {
	outputs := []*shared.ConfigOutput{&c.Output}
	return outputs
}

// GetMetadata gets ConfigMetadata, part of ConfigContainer
func (c *Config) GetMetadata() *shared.ConfigMetadata {
	return &c.Metadata
}

// GetSchedule gets ConfigSchedule, part of ConfigContainer
func (c *Config) GetSchedule() *shared.ConfigSchedule {
	return &c.Schedule
}

// ConfigInput is config input s3
type ConfigInput struct {
	Content    shared.SourceDataFormatter
	Filter     string
	ErrorLimit shared.ErrorLimit
}

// Config is the internal struct for job config
type Config struct {
	DBConnection shared.GreenplumConnection
	Source       ConfigS3Source
	Input        ConfigInput
	Output       shared.ConfigOutput
	Metadata     shared.ConfigMetadata
	Schedule     shared.ConfigSchedule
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

	if !strings.HasPrefix(c.Source.URL, s3URLPrefix) {
		return errWrongURL
	}

	port := c.DBConnection.Port
	if port <= 0 || port >= 65536 {
		return errors.New("Invalid config parameter 'Port'")
	}
	if c.Input.Content == nil {
		return errMissingInputValue
	}

	err := c.Output.Validate()
	if err != nil {
		return err
	}
	return nil
}
