package jobconfig

import (
	"errors"
	"github.com/pivotal/gp-stream-server/common/jobconfig/rabbitmqconfig"
	"io/ioutil"

	"github.com/pivotal/gp-stream-server/common/jobconfig/fileconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
	"gopkg.in/yaml.v2"
)

// errors and messages
var (
	ErrTooManySources            = errors.New("too many sources in config file, just use one of KAFKA|FILE|RABBITMQ")
	ErrNoSourcesFound            = errors.New("no sources found in config file, use one of KAFKA|FILE|RABBITMQ")
	msgParseConfigFailToReadFile = "ParseConfig failed to read config file"
)

// JobConfig is a container with all job type
type JobConfig struct {
	Kafka       *kafkaconfig.Config
	File        *fileconfig.Config
	RabbitMQ    *rabbitmqconfig.Config
	YamlContent []byte // yaml content
}

// NewJobConfig returns a new JobConfig
func NewJobConfig(k *kafkaconfig.Config, f *fileconfig.Config, r *rabbitmqconfig.Config) *JobConfig {
	return &JobConfig{
		Kafka:    k,
		File:     f,
		RabbitMQ: r,
	}
}

// ConfigDetector is used to detect the type of a config file
type ConfigDetector struct {
	Kafka    *struct{} `yaml:"KAFKA"`
	File     *struct{} `yaml:"FILE"`
	RabbitMQ *struct{} `yaml:"RABBITMQ"`
}

func (detector ConfigDetector) validate() error {
	count := 0
	if detector.Kafka != nil {
		count++
	}
	if detector.File != nil {
		count++
	}
	if detector.RabbitMQ != nil {
		count++
	}
	if count == 0 {
		return ErrNoSourcesFound
	}
	if count > 1 {
		return ErrTooManySources
	}
	return nil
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
	if err = detector.validate(); err != nil {
		return nil, err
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
	} else if detector.RabbitMQ != nil {
		cfg.RabbitMQ, err = rabbitmqconfig.ParseConfig(data)
		if err != nil {
			return
		}
	} else {
		return nil, ErrNoSourcesFound
	}
	cfg.YamlContent = data
	return
}

func (config *JobConfig) GetContainer() (container shared.ConfigCommonContainer, err error) {
	if config.Kafka != nil {
		container = config.Kafka
	} else if config.File != nil {
		container = config.File
	} else if config.RabbitMQ != nil {
		container = config.RabbitMQ
	} else {
		return nil, errors.New("both is empty")
	}
	return
}

// GetDBConf gets dbconf
func (config *JobConfig) GetDBConf() (dbconf *shared.GreenplumConnection, err error) {
	if err = config.validateSourceCount(); err != nil {
		return nil, err
	}
	file, kafka, rabbitmq := config.File, config.Kafka, config.RabbitMQ
	switch {
	case kafka != nil:
		dbconf = &config.Kafka.DBConnection
	case file != nil:
		dbconf = &config.File.DBConnection
	case rabbitmq != nil:
		dbconf = &config.RabbitMQ.DBConnection
	}
	return
}

// IsKafka config
func (config *JobConfig) IsKafka() bool {
	return config.Kafka != nil
}

func (config *JobConfig) IsFile() bool {
	return config.File != nil
}

func (config *JobConfig) IsRabbitMQ() bool {
	return config.RabbitMQ != nil
}

func (config *JobConfig) validateSourceCount() error {
	count := 0
	if config.IsKafka() {
		count++
	}
	if config.IsFile() {
		count++
	}
	if config.IsRabbitMQ() {
		count++
	}
	if count == 0 {
		return ErrNoSourcesFound
	}
	if count > 1 {
		return ErrTooManySources
	}
	return nil
}

// Validate the config
func (config *JobConfig) Validate() error {
	if config.IsKafka() {
		return config.Kafka.Validate()
	}
	if config.IsFile() {
		return config.File.Validate()
	}
	if config.IsRabbitMQ() {
		return config.RabbitMQ.Validate()
	}
	return ErrNoSourcesFound
}
