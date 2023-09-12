package jobconfig

import (
	"errors"
	"github.com/pivotal/gp-stream-server/common/jobconfig/fileconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/rabbitmqconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
	"gopkg.in/yaml.v2"
	"io/ioutil"
)

// errors and messages
var (
	ErrTooManySources            = errors.New("too many sources in config file, just use one of KAFKA|FILE|RABBITMQ")
	ErrNoSourcesFound            = errors.New("no sources found in config file, use one of KAFKA|FILE|RABBITMQ")
	msgParseConfigFailToReadFile = "ParseForeignSourceJobConfigOfV2 failed to read config file"
)

// JobConfig is a container with all job type,
// If our job is to load data from foreign source to gpdb, it's named "foreign source job",
// foreign source may be one of:
//
//		1.kafka
//		2.file
//		3.rabbitmq
//	 ...
//
// If our job is to unload data from gpdb to foreign target, it's named "foreign target job",
//
//	 1.file
//		...
//
// We only implement "foreign target file" in this version
type JobConfig struct {
	// foreign source -> gpdb jobs
	ForeignSourceKafka    *kafkaconfig.ForeignSourceJobConfig
	ForeignSourceFile     *fileconfig.ForeignSourceJobConfig
	ForeignSourceRabbitMQ *rabbitmqconfig.ForeignSourceJobConfig

	// gpdb -> foreign target jobs
	ForeignTargetFile *fileconfig.ForeignTargetJobConfig

	yamlContent []byte // yaml content
}

// NewJobConfig returns a new JobConfig
func NewJobConfig(foreignSourceKafka *kafkaconfig.ForeignSourceJobConfig, foreignSourceFile *fileconfig.ForeignSourceJobConfig, foreignSourceRabbitMQ *rabbitmqconfig.ForeignSourceJobConfig,
	foreignTargetFile *fileconfig.ForeignTargetJobConfig) *JobConfig {
	return &JobConfig{
		ForeignSourceKafka:    foreignSourceKafka,
		ForeignSourceFile:     foreignSourceFile,
		ForeignSourceRabbitMQ: foreignSourceRabbitMQ,
		ForeignTargetFile:     foreignTargetFile,
	}
}

func (config *JobConfig) GetYamlContent() []byte {
	return config.yamlContent
}

func (config *JobConfig) SetYamlContent(yamlContent []byte) {
	config.yamlContent = yamlContent
}

func (config *JobConfig) GetContainer() (container shared.ConfigCommonContainer, err error) {
	if config.ForeignSourceKafka != nil {
		container = config.ForeignSourceKafka
	} else if config.ForeignSourceFile != nil {
		container = config.ForeignSourceFile
	} else if config.ForeignSourceRabbitMQ != nil {
		container = config.ForeignSourceRabbitMQ
	} else {
		return nil, errors.New("both is empty")
	}
	return
}

// GetGreenplumConnection gets greenplum connection
func (config *JobConfig) GetGreenplumConnection() *shared.GreenplumConnection {
	if config.IsForeignSourceKafka() {
		return &config.ForeignSourceKafka.DBConnection
	}
	if config.IsForeignSourceFile() {
		return &config.ForeignSourceFile.DBConnection
	}
	if config.IsForeignSourceRabbitMQ() {
		return &config.ForeignSourceRabbitMQ.DBConnection
	}
	if config.IsForeignTargetFile() {
		return &config.ForeignTargetFile.DBConnection
	}
	return nil
}

func (config *JobConfig) IsForeignSourceKafka() bool {
	return config.ForeignSourceKafka != nil
}

func (config *JobConfig) IsForeignSourceFile() bool {
	return config.ForeignSourceFile != nil
}

func (config *JobConfig) IsForeignSourceRabbitMQ() bool {
	return config.ForeignSourceRabbitMQ != nil
}

func (config *JobConfig) IsForeignTargetFile() bool {
	return config.ForeignTargetFile != nil
}

// Validate the config
func (config *JobConfig) Validate() error {
	count := 0
	if config.IsForeignSourceKafka() {
		if err := config.ForeignSourceKafka.Validate(); err != nil {
			return err
		}
		count++
	}
	if config.IsForeignSourceFile() {
		if err := config.ForeignSourceFile.Validate(); err != nil {
			return err
		}
		count++
	}
	if config.IsForeignSourceRabbitMQ() {
		if err := config.ForeignSourceRabbitMQ.Validate(); err != nil {
			return err
		}
		count++
	}
	if config.IsForeignTargetFile() {
		if err := config.ForeignTargetFile.Validate(); err != nil {
			return err
		}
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

// ConfigDetectorForV1AndV2 is used to detect the type of config file, only used for V1 and V2 config
type ConfigDetectorForV1AndV2 struct {
	Kafka    *struct{} `yaml:"KAFKA"`
	File     *struct{} `yaml:"FILE"`
	RabbitMQ *struct{} `yaml:"RABBITMQ"`
}

func (detector ConfigDetectorForV1AndV2) validate() error {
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
	detector := ConfigDetectorForV1AndV2{}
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
		cfg.ForeignSourceKafka, err = kafkaconfig.ParseConfig(data)
		if err != nil {
			return
		}
	} else if detector.File != nil {
		cfg.ForeignSourceFile, err = fileconfig.ParseForeignSourceJobConfigOfV2(data)
		if err != nil {
			return
		}
	} else if detector.RabbitMQ != nil {
		cfg.ForeignSourceRabbitMQ, err = rabbitmqconfig.ParseConfig(data)
		if err != nil {
			return
		}
	} else {
		return nil, ErrNoSourcesFound
	}
	cfg.yamlContent = data
	return
}
