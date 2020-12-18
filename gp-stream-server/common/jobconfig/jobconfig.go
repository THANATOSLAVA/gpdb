package jobconfig

import (
	"errors"
	"io/ioutil"
	"strings"

	"github.com/pivotal/gp-stream-server/common/jobconfig/fileconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
	"gopkg.in/yaml.v2"
)

// errors and messages
var (
	ErrBothKafkaAndFileExist     = errors.New("Both KAFKA and FILE exist")
	ErrKafkaAndFileNotFound      = errors.New("Must specify either KAFKA or FILE in config")
	msgParseConfigFailToReadFile = "ParseConfig failed to read config file"
)

// JobConfig is a container with all job type
type JobConfig struct {
	Kafka       *kafkaconfig.Config
	File        *fileconfig.Config
	YamlContent []byte // yaml content
}

// NewJobConfig returns a new JobConfig
func NewJobConfig(k *kafkaconfig.Config, f *fileconfig.Config) *JobConfig {
	return &JobConfig{
		Kafka: k,
		File:  f,
	}
}

// GetConfigKey gets unique job key
func (config *JobConfig) GetConfigKey() string {
	if config.Kafka != nil {
		return config.Kafka.GetConfigKey()
	}
	if config.File != nil {
		return config.File.GetConfigKey()
	}
	return ""
}

// ConfigDetector is used to detect the type of a config file
type ConfigDetector struct {
	Kafka *struct{} `yaml:"KAFKA"`
	File  *struct{} `yaml:"FILE"`
}

// ParseConfig reads config file then parse and validate the config.
func ParseConfig(configFile string) (jc *JobConfig, err error) {
	defer func() { err = util.ErrWrapf(err, msgParseConfigFailToReadFile+": \"%s\"", configFile) }()
	data, err := ioutil.ReadFile(configFile)
	if err != nil {
		return
	}
	return ParseConfigContent(data)
}

// ParseConfigContent reads config file content then parse and validate the config.
func ParseConfigContent(data []byte) (cfg *JobConfig, err error) {
	defer func() { err = util.ErrWrap(err, "ParseConfigContent failed") }()
	cfg = &JobConfig{}
	detector := ConfigDetector{}
	if err = yaml.Unmarshal(data, &detector); err != nil {
		return
	}
	if detector.Kafka != nil && detector.File != nil {
		return nil, ErrBothKafkaAndFileExist
	}
	data, err = shared.ConvertConfigMapping(data)
	if err != nil {
		return
	}
	if detector.Kafka != nil {
		cfg.Kafka, err = kafkaconfig.ParseConfig(data)
		if err != nil {
			return
		}
	} else if detector.File != nil {
		cfg.File, err = fileconfig.ParseConfig(data)
		if err != nil {
			return
		}
	} else {
		return nil, ErrKafkaAndFileNotFound
	}
	cfg.Standardize()
	cfg.YamlContent = data
	return
}

func (config *JobConfig) GetContainer() (container shared.ConfigCommonContainer, err error) {
	if config.Kafka != nil {
		container = config.Kafka
	} else if config.File != nil {
		container = config.File
	} else {
		return nil, errors.New("both is empty")
	}
	return
}

// GetDBConf gets dbconf
func (config *JobConfig) GetDBConf() (dbconf *shared.GreenplumConnection, err error) {
	file, kafka := config.File, config.Kafka
	switch {
	case file == nil && kafka == nil:
		return nil, ErrKafkaAndFileNotFound
	case file != nil && kafka != nil:
		return nil, ErrBothKafkaAndFileExist
	case kafka != nil:
		dbconf = &config.Kafka.DBConnection
	case file != nil:
		dbconf = &config.File.DBConnection
	}
	return
}

// Standardize converts elements in the config to the standard config items. e.g.: Make string enums to lower cases.
func (config *JobConfig) Standardize() {
	if config.Kafka != nil {
		config.Kafka.Output.Mode = strings.ToLower(config.Kafka.Output.Mode)
	}
	if config.File != nil {
		config.File.Output.Mode = strings.ToLower(config.File.Output.Mode)
	}
}
