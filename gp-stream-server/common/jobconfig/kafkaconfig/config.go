package kafkaconfig

import (
	"crypto/md5"
	"encoding/hex"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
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
	DefaultBatchSize             = 200
)
const (
	DataLocationValue = iota
	DataLocationKey
	DataLocationKeyValue
)

type ConfigVersion struct {
	Version *string `yaml:"VERSION" default:"1"`
}

type ConfigPoll struct {
	Timeout   int64 `yaml:"TIMEOUT" default:"1000"`
	BatchSize int   `yaml:"BATCHSIZE" default:"200"`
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
type ConfigKafka struct {
	Source   ConfigKafkaSource     `yaml:"SOURCE"`
	Input    shared.ConfigInput    `yaml:"INPUT"`
	Output   shared.ConfigOutput   `yaml:"OUTPUT"`
	Commit   ConfigKafkaCommit     `yaml:"COMMIT"`
	Metadata shared.ConfigMetadata `yaml:"METADATA"`
	//TODO: remame ConfigPoll to ConfigKafkaPoll
	Poll       ConfigPoll        `yaml:"POLL"`
	Task       ConfigTask        `yaml:"TASK"`
	Properties map[string]string `yaml:"PROPERTIES" default:"EMPTY"`
}

func (ck *ConfigKafka) GetInput() *shared.ConfigInput {
	return &ck.Input
}

func (ck *ConfigKafka) GetOutput() *shared.ConfigOutput {
	return &ck.Output
}

func (ck *ConfigKafka) GetMetadata() *shared.ConfigMetadata {
	return &ck.Metadata
}

type Config struct {
	DBConnection shared.GreenplumConnection
	Kafka        ConfigKafka `yaml:"KAFKA"`
}

func (c *Config) GetKafkaOutputTable() string {
	return c.Kafka.Output.Table
}

func (c *Config) GetConfigKey() string {
	return c.v132hash()
}

// JobId and TableKey's hash algorithm
func (c *Config) v132hash() string {
	hasher := md5.New()
	//default write sequence is dictionary order way with config field names
	hasher.Write([]byte(c.DBConnection.Database))
	hasher.Write([]byte(c.Kafka.Output.Schema))
	hasher.Write([]byte(c.Kafka.Output.Table))
	hasher.Write([]byte(c.Kafka.Source.Topic))
	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}

// Notice: This API only could be used in test or internal checking,
// e.g: old conf key generation or jobId's validation
func (c *Config) v130Hash() string {
	hasher := md5.New()
	//default write sequence is dictionary order way with config field names
	hasher.Write([]byte(c.DBConnection.Database))
	hasher.Write([]byte(c.Kafka.Metadata.Schema))
	hasher.Write([]byte(c.Kafka.Output.Table))
	hasher.Write([]byte(c.Kafka.Source.Topic))
	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}

// Notice: This API only could be used in test or internal checking,
// e.g: old conf key generation or jobId's validation
func (c *Config) v126Hash() string {
	hasher := md5.New()
	hasher.Write([]byte(c.Kafka.Metadata.Schema))
	hasher.Write([]byte(c.Kafka.Output.Table))
	hasher.Write([]byte(c.Kafka.Source.Topic))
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
	if commit.MaxRow < 0 {
		return errors.Errorf("Invalid config parameter 'Kafka.Commit.Max_row'")
	}

	if commit.Interval < 0 {
		return errors.Errorf("Invalid config parameter 'Kafka.Commit.Interval'")
	}

	if commit.MaxRow == 0 && commit.Interval == 0 {
		return errors.Errorf("Must specify non-zero value for at least one of 'Kafka.Commit.Max_row' and 'Kafka.Commit.Interval'")
	}
	return nil
}

var (
	errPollTimeout = errors.New("Invalid config parameter: 'Kafka.Poll.Timeout' should >= 100, (Kafka.Poll.Timout = min(Kafka.Poll.Timout, Kafka.Commit.Interval))")
)

func validateConfigPoll(poll *ConfigPoll, interval int64, maxRow int64) error {
	if poll.BatchSize < 0 {
		return errors.Errorf("Invalid config parameter 'Kafka.Poll.BatchSize'")
	}
	//TODO: the error message should show the range
	if poll.Timeout > interval && interval != 0 {
		gplog.Debug("'Kafka.Poll.Timeout' %d is bigger than 'Kafka.Commit.Interval' %d, use 'Kafka.Commit.Interval'",
			poll.Timeout, interval)
		poll.Timeout = interval
	}
	if poll.Timeout < 100 {
		return errPollTimeout
	}
	if maxRow != 0 && maxRow < int64(poll.BatchSize) {
		return errors.Errorf("'Kafka.Poll.BatchSize' is bigger than 'Kafka.Commit.Max_row'")
	}
	return nil
}

func (config *Config) Validate() error {
	port := config.DBConnection.Port
	if port <= 0 || port >= 65536 {
		return errors.Errorf("Invalid config parameter 'Port'")
	}
	err := config.Kafka.Input.Validate()
	if err != nil {
		return err
	}
	err = validateConfigKafkaCommit(&config.Kafka.Commit)
	if err != nil {
		return err
	}
	//interval and maxrow are both parsed sucessfully in validateConfigKafkaCommit
	//so there is no err here
	//interval, _ := strconv.ParseInt(config.Kafka.Commit.Interval, 10, 64)
	//maxRow, _ := strconv.ParseInt(config.Kafka.Commit.MaxRow, 10, 64)
	err = validateConfigPoll(&config.Kafka.Poll, config.Kafka.Commit.Interval, config.Kafka.Commit.MaxRow)
	if err != nil {
		return err
	}
	if config.Kafka.Input.Option.Format == "DELIMITED" {
		if config.Kafka.Input.Option.DelimitedOption.Delimiter == "" {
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
	} else {
		return nil, errors.Errorf("Invalid version number %s", *version.Version)
	}
	err = cfg.Validate()
	if err != nil {
		return nil, err
	}
	return cfg, nil
}
