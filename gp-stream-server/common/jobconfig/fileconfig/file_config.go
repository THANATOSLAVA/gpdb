package fileconfig

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

var (
	errMissingURL = errors.New("Missing file URL")
	errWrongURL   = errors.New("URL must begin with file://")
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

// ConfigFile contains file job config
type ConfigFile struct {
	Source   ConfigFileSource      `yaml:"SOURCE"`
	Input    shared.ConfigInput    `yaml:"INPUT"`
	Output   shared.ConfigOutput   `yaml:"OUTPUT"`
	Metadata shared.ConfigMetadata `yaml:"METADATA"`
}

// GetInput gets ConfigInput, part of ConfigContainer
func (cf *ConfigFile) GetInput() *shared.ConfigInput {
	return &cf.Input
}

// GetOutput gets ConfigOutput, part of ConfigContainer
func (cf *ConfigFile) GetOutput() *shared.ConfigOutput {
	return &cf.Output
}

// GetMetadata gets ConfigMetadata, part of ConfigContainer
func (cf *ConfigFile) GetMetadata() *shared.ConfigMetadata {
	return &cf.Metadata
}

// Config is the internal struct for job config
type Config struct {
	DBConnection shared.GreenplumConnection
	File         ConfigFile
}

// ParseConfig parse byte string and construct job config
func ParseConfig(data []byte) (*Config, error) {
	v1, err := ParseFileConfigV1(data)
	if err != nil {
		return nil, err
	}
	return BuildConfigFromV1(v1), nil
	// FIXME(lack of Validate() without kafka portion)
}

// GetConfigKey gets unique job key
func (config *Config) GetConfigKey() string {
	hasher := md5.New()
	hasher.Write([]byte(config.DBConnection.Database))
	hasher.Write([]byte(config.File.Metadata.Schema))
	hasher.Write([]byte(config.File.Output.Table))
	hasher.Write([]byte(config.File.Source.Url))
	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}

// Validate checks for incorrect config values
func (config *Config) Validate() error {
	if config.File.Source.Url == "" {
		// Shouldn't happen, catch by validateNode
		return errMissingURL
	}

	if !strings.HasPrefix(config.File.Source.Url, fileUrlPrefix) {
		return errWrongURL
	}

	port := config.DBConnection.Port
	if port <= 0 || port >= 65536 {
		return errors.New("Invalid config parameter 'Port'")
	}

	return config.File.Input.Validate()
}
