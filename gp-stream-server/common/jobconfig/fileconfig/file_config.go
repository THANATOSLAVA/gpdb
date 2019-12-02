package fileconfig

import (
	"errors"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

type ConfigFileSource struct {
	Url string `yaml:"URL"`
}

type ConfigFile struct {
	Source   ConfigFileSource      `yaml:"SOURCE"`
	Input    shared.ConfigInput    `yaml:"INPUT"`
	Output   shared.ConfigOutput   `yaml:"OUTPUT"`
	Metadata shared.ConfigMetadata `yaml:"METADATA"`
}

type Config struct {
	DBConnection shared.GreenplumConnection
	File         ConfigFile
}

func ParseConfig(data []byte) (*Config, error) {
	v1, err := ParseFileConfigV1(data)
	if err != nil {
		return nil, err
	}
	return BuildConfigFromV1(v1), nil
}

func (config *Config) Validate() error {
	if config.File.Source.Url == "" {
		return errors.New("Missing file URL")
	}

	port := config.DBConnection.Port
	if port <= 0 || port >= 65536 {
		return errors.New("Invalid config parameter 'Port'")
	}

	return config.File.Input.Validate()
}
