package jobconfig

import (
	"errors"
	"io/ioutil"

	"github.com/pivotal/gp-stream-server/common/jobconfig/fileconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
	"gopkg.in/yaml.v2"
)

var (
	ErrBothKafkaAndFileExist = errors.New("Both KAFKA and FILE exist")
	ErrKafkaAndFileNotFound  = errors.New("Must specify either KAFKA or FILE in config")
)

// JobConfig is a container with all job type
type JobConfig struct {
	Schedule *shared.ConfigSchedule
	Kafka    *kafkaconfig.Config
	File     *fileconfig.Config
}

// NewJobConfig returns a new JobConfig
func NewJobConfig() *JobConfig {
	// TODO: implement
	return &JobConfig{}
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
func ParseConfig(configFile string) (*JobConfig, error) {
	var cfg JobConfig
	data, err := ioutil.ReadFile(configFile)
	if err != nil {
		return nil, util.ErrWrapf(err, "Failed to read config file \"%s\"", configFile)
	}

	detector := ConfigDetector{}
	if err = yaml.Unmarshal(data, &detector); err != nil {
		return nil, util.ErrWrapf(err, "Failed to detect config file type \"%s\"", configFile)
	}

	if detector.Kafka != nil && detector.File != nil {
		return nil, ErrBothKafkaAndFileExist
	}
	data, err = shared.ConvertConfigMapping(data)
	if err != nil {
		return nil, util.ErrWrapf(err, "failed to convert config mapping of file : %s", configFile)
	}
	if detector.Kafka != nil {
		cfg.Kafka, err = kafkaconfig.ParseConfig(data)
		if err != nil {
			return nil, err
		}
		cfg.Schedule = &cfg.Kafka.Schedule
	} else if detector.File != nil {
		cfg.File, err = fileconfig.ParseConfig(data)
		if err != nil {
			return nil, err
		}
		cfg.Schedule = &cfg.File.Schedule
	} else {
		return nil, ErrKafkaAndFileNotFound
	}

	return &cfg, nil
}

func (c *JobConfig) GetContainer() (container shared.ConfigCommonContainer, err error) {
	if c.Kafka != nil {
		container = c.Kafka
	} else if c.File != nil {
		container = c.File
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
