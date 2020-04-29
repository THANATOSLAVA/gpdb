package kafkaconfig

import (
	"crypto/md5"
	"encoding/hex"
	"strings"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
	yaml "gopkg.in/yaml.v2"
)

const (
	HistoryTablePrefix           = "gpkafka"
	DeprecatedHistoryTablePrefix = "deprecate"
	CommonDelimiter              = "_"
	DefaultLocalPort             = 8080
	defaultIntervalMS            = 5000
	defaultPollBatchSizeSeed     = 100
	defaultPollTimeoutMsSeed     = 1000
)

const (
	DataLocationValue = iota
	DataLocationKey
	DataLocationKeyValue
)

// maxCount or intervalms error
var (
	ErrMaxCountOrIntervalInvalid = errors.New("batch max count or interval can not be less than 0")
)

type ConfigVersion struct {
	Version *string `yaml:"VERSION" default:"1"`
}

// ConfigPoll TODO replace yaml parsing
type ConfigPoll struct {
	Timeout   int64 `yaml:"TIMEOUT" default:"1000"`
	BatchSize int   `yaml:"BATCHSIZE" default:"200"`
}

// the ConfigPoll is not used anymore.
// It will be reset to default value even though configed in yaml file.
// BatchSize =  maxRow == 0 ? 100:min(100, maxRow)
// Timeout = interval == 0 ? 1000:min(1000, interval)
func (cp *ConfigPoll) reset(maxCount int64, intervalMs int64) {
	cp.setBatchSize(int(maxCount))
	cp.setTimeout(intervalMs)
}

func (cp *ConfigPoll) setBatchSize(maxCount int) {
	if 0 < maxCount && maxCount < defaultPollBatchSizeSeed {
		cp.BatchSize = maxCount
		return
	}
	cp.BatchSize = defaultPollBatchSizeSeed
}

func (cp *ConfigPoll) setTimeout(intervalMs int64) {
	if 0 < intervalMs && intervalMs < defaultPollTimeoutMsSeed {
		cp.Timeout = intervalMs
		return
	}
	cp.Timeout = defaultPollTimeoutMsSeed
}

type ConfigKafkaCommit struct {
	MaxRow   int64 `yaml:"MAX_ROW"`
	Interval int64 `yaml:"MINIMAL_INTERVAL"`
}

type ConfigKafkaSource struct {
	Brokers string `yaml:"BROKERS"`
	Topic   string `yaml:"TOPIC"`
}

type ConfigTask struct {
	BatchSQL      string `yaml:"POST_BATCH_SQL" default:"NULL"`
	BatchInterval uint64 `yaml:"BATCH_INTERVAL"`
}

type Config struct {
	DBConnection shared.GreenplumConnection

	Source     ConfigKafkaSource     `yaml:"SOURCE"`
	Input      shared.ConfigInput    `yaml:"INPUT"`
	Output     shared.ConfigOutput   `yaml:"OUTPUT"`
	Commit     ConfigKafkaCommit     `yaml:"COMMIT"`
	Metadata   shared.ConfigMetadata `yaml:"METADATA"`
	Poll       ConfigPoll            `yaml:"POLL, omitempty"` // discard it, users may use it already
	Task       ConfigTask            `yaml:"TASK"`
	Properties map[string]string     `yaml:"PROPERTIES" default:"EMPTY"`
	Schedule   shared.ConfigSchedule `yaml:"SCHEDULE"`
}

func (c *Config) GetInput() *shared.ConfigInput {
	return &c.Input
}

func (c *Config) GetOutput() *shared.ConfigOutput {
	return &c.Output
}

func (c *Config) GetMetadata() *shared.ConfigMetadata {
	return &c.Metadata
}

func (c *Config) GetSchedule() *shared.ConfigSchedule {
	return &c.Schedule
}

func (c *Config) GetKafkaOutputTable() string {
	return c.Output.Table
}

func (c *Config) GetConfigKey() string {
	return c.v132hash()
}

// JobId and TableKey's hash algorithm
func (c *Config) v132hash() string {
	hasher := md5.New()
	//default write sequence is dictionary order way with config field names
	hasher.Write([]byte(c.DBConnection.Database))
	hasher.Write([]byte(c.Output.Schema))
	hasher.Write([]byte(c.Output.Table))
	hasher.Write([]byte(c.Source.Topic))
	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}

// Notice: This API only could be used in test or internal checking,
// e.g: old conf key generation or jobId's validation
func (c *Config) v130Hash() string {
	hasher := md5.New()
	//default write sequence is dictionary order way with config field names
	hasher.Write([]byte(c.DBConnection.Database))
	hasher.Write([]byte(c.Metadata.Schema))
	hasher.Write([]byte(c.Output.Table))
	hasher.Write([]byte(c.Source.Topic))
	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}

// Notice: This API only could be used in test or internal checking,
// e.g: old conf key generation or jobId's validation
func (c *Config) v126Hash() string {
	hasher := md5.New()
	hasher.Write([]byte(c.Metadata.Schema))
	hasher.Write([]byte(c.Output.Table))
	hasher.Write([]byte(c.Source.Topic))
	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}

type HistoryTableProvider interface {
	GetHistoryTable() string
	GetHistoryTableKey() string
	GetDeprecatedHistoryTable() string
}

type V126HistoryTableProvider Config
type V130HistoryTableProvider Config
type V132HistoryTableProvider Config

// This API is V1.3.1's default provider
func (config *Config) NewV126HistoryTableProvider() HistoryTableProvider {
	return (*V126HistoryTableProvider)(config)
}

func (config *Config) NewV130HistoryTableProvider() HistoryTableProvider {
	return (*V130HistoryTableProvider)(config)
}

func (config *Config) NewV131HistoryTableProvider() HistoryTableProvider {
	return (*V126HistoryTableProvider)(config)
}

func (config *Config) NewV132HistoryTableProvider() HistoryTableProvider {
	return (*V132HistoryTableProvider)(config)
}

func (config *Config) NewDefaultHistoryTableProvider() HistoryTableProvider {
	return (*V132HistoryTableProvider)(config)
}

// GetHistoryTable based on config file.
// Warning: Don't change it!
func (d *V126HistoryTableProvider) GetHistoryTable() string {
	cfg := (*Config)(d)
	return strings.Join([]string{
		HistoryTablePrefix,
		cfg.GetKafkaOutputTable(),
		d.GetHistoryTableKey(),
	}, CommonDelimiter)
}

func (d *V126HistoryTableProvider) GetDeprecatedHistoryTable() string {
	cfg := (*Config)(d)
	return strings.Join([]string{
		DeprecatedHistoryTablePrefix,
		cfg.GetKafkaOutputTable(),
		d.GetHistoryTableKey(),
	}, CommonDelimiter)
}

// Generate history table key based on config file.
// Warning: Don't change it!
func (d *V126HistoryTableProvider) GetHistoryTableKey() string {
	config := (*Config)(d)
	return config.v126Hash()
}

func (d *V130HistoryTableProvider) GetHistoryTable() string {
	cfg := (*Config)(d)
	return strings.Join([]string{
		HistoryTablePrefix,
		cfg.GetKafkaOutputTable(),
		d.GetHistoryTableKey(),
	}, CommonDelimiter)
}

func (d *V130HistoryTableProvider) GetDeprecatedHistoryTable() string {
	cfg := (*Config)(d)
	return strings.Join([]string{
		DeprecatedHistoryTablePrefix,
		cfg.GetKafkaOutputTable(),
		d.GetHistoryTableKey(),
	}, CommonDelimiter)
}

func (d *V130HistoryTableProvider) GetHistoryTableKey() string {
	config := (*Config)(d)
	return config.v130Hash()
}

func (d *V132HistoryTableProvider) GetHistoryTable() string {
	cfg := (*Config)(d)
	return strings.Join([]string{
		HistoryTablePrefix,
		cfg.GetKafkaOutputTable(),
		d.GetHistoryTableKey(),
	}, CommonDelimiter)
}

func (d *V132HistoryTableProvider) GetDeprecatedHistoryTable() string {
	cfg := (*Config)(d)
	return strings.Join([]string{
		DeprecatedHistoryTablePrefix,
		cfg.GetKafkaOutputTable(),
		d.GetHistoryTableKey(),
	}, CommonDelimiter)
}

func (d *V132HistoryTableProvider) GetHistoryTableKey() string {
	config := (*Config)(d)
	return config.v132hash()
}

func validateConfigKafkaCommit(commit *ConfigKafkaCommit) error {
	if nil == commit {
		return nil
	}
	// for kafka job, MaxRow > 200?
	if commit.MaxRow < 0 || commit.Interval < 0 {
		return ErrMaxCountOrIntervalInvalid
	}
	// if both empty, then they will be set as default values.
	// default interval default 5000 ms, maxRow null
	if commit.MaxRow == 0 && commit.Interval == 0 {
		commit.Interval = defaultIntervalMS
	}
	return nil
}

func (config *Config) Validate() error {
	port := config.DBConnection.Port
	if port <= 0 || port >= 65536 {
		return errors.Errorf("Invalid config parameter 'Port'")
	}
	err := config.Input.Validate()
	if err != nil {
		return err
	}
	err = validateConfigKafkaCommit(&config.Commit)
	if err != nil {
		return err
	}
	cp := &config.Poll
	cp.reset(config.Commit.MaxRow, config.Commit.Interval)
	if config.Input.Option.Format == "DELIMITED" {
		if config.Input.Option.DelimitedOption.Delimiter == "" {
			return errors.Errorf("Delimited formatter need 'DELIMITER' config")
		}
	}

	return nil
}

func ParseConfig(data []byte) (cfg *Config, err error) {
	version := ConfigVersion{}
	if err = yaml.Unmarshal(data, &version); err != nil {
		err = util.ErrWrap(err, "Failed to parse config file")
		return
	}

	if version.Version == nil || *version.Version == "1" {
		var v1 *ConfigV1
		v1, err = ParseConfigV1(data)
		if err != nil {
			return
		}
		cfg = BuildConfigFromV1(v1)
	} else if *version.Version == "2" {
		var v2 *ConfigV2
		v2, err = ParseConfigV2(data)
		if err != nil {
			return
		}
		cfg, err = BuildConfigFromV2(v2)
		if err != nil {
			return
		}
		err = cfg.Schedule.Validate()
		if err != nil {
			return
		}
	} else {
		return nil, errors.Errorf("Invalid version number %s", *version.Version)
	}
	err = cfg.Validate()
	if err != nil {
		return nil, err
	}
	return cfg, nil
}
