package kafkaconfig

import (
	"crypto/md5"
	"encoding/hex"
	"io/ioutil"
	"os"
	"reflect"
	"strconv"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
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

// fields with default value can be not configured
type Column struct {
	Name string `yaml:"NAME"`
	Type string `yaml:"TYPE"`
}

type ColumnMap struct {
	Name       string `yaml:"NAME"`
	Expression string `yaml:"EXPRESSION"`
}

type ConfigVersion struct {
	Version *string `yaml:"VERSION" default:"1"`
}

type ConfigKafkaInputOption struct {
	Columns []Column `yaml:"COLUMNS" default:"EMPTY"`
	//Format is only used for V1
	Format          string `yaml:"FORMAT"`
	Location        int
	DelimitedOption struct {
		Delimiter string `yaml:"DELIMITER"`
	} `yaml:"DELIMITED_OPTION" default:"EMPTY"`
	AvroOption struct {
		SchemaURL string `yaml:"SCHEMA_REGISTRY_ADDR"`
	} `yaml:"AVRO_OPTION" default:"EMPTY"`
	//KeyValueOption is used for V2
	KeyValueOption struct {
		KeyOption   *ConfigKafkaInputOption
		ValueOption *ConfigKafkaInputOption
	}
	CustomOption struct {
		Name     string `yaml:"NAME"`
		ParamStr string `yaml:"PARAMSTR"`
	} `yaml:"CUSTOM_OPTION" default:"EMPTY"`
}

type ConfigPoll struct {
	Timeout   int64 `yaml:"TIMEOUT" default:"1000"`
	BatchSize int   `yaml:"BATCHSIZE" default:"200"`
}

type ConfigKafkaMetadata struct {
	Schema string `yaml:"SCHEMA" default:"$Output.Schema"`
}

type ConfigKafkaCommit struct {
	MaxRow   int64 `yaml:"MAX_ROW"`
	Interval int64 `yaml:"MINIMAL_INTERVAL"`
}

type ConfigKafkaOutput struct {
	Table           string      `yaml:"TABLE"`
	Schema          string      `yaml:"SCHEMA" default:"public"`
	Mode            string      `yaml:"MODE" default:"insert"`
	MatchColumns    []string    `yaml:"MATCH_COLUMNS" default:"EMPTY"`
	UpdateColumns   []string    `yaml:"UPDATE_COLUMNS" default:"EMPTY"`
	UpdateCondition string      `yaml:"UPDATE_CONDITION" default:"NULL"`
	Mapping         []ColumnMap `yaml:"MAPPING" default:"EMPTY"`
}

type ConfigKafkaInputSource struct {
	Brokers    string `yaml:"BROKERS"`
	Topic      string `yaml:"TOPIC"`
	Encryption bool   `yaml:"ENCRYPTION"`
}

type ConfigKafkaInput struct {
	Source        ConfigKafkaInputSource `yaml:"SOURCE"`
	Option        ConfigKafkaInputOption
	Filter        string `yaml:"FILTER" default:"NULL"`
	ErrorLimit    string `yaml:"ERROR_LIMIT"`
	LocalHostname string `yaml:"LOCAL_HOSTNAME" default:"$hostname"`
	LocalPort     int    `yaml:"LOCAL_PORT" default:"8080"`
}
type ConfigTask struct {
	BatchSQL      string `yaml:"POST_BATCH_SQL" default:"NULL"`
	BatchInterval uint64 `yaml:"BATCH_INTERVAL"`
}
type ConfigKafka struct {
	Input    ConfigKafkaInput    `yaml:"INPUT"`
	Output   ConfigKafkaOutput   `yaml:"OUTPUT"`
	Commit   ConfigKafkaCommit   `yaml:"COMMIT"`
	Metadata ConfigKafkaMetadata `yaml:"METADATA"`
	//TODO: remame ConfigPoll to ConfigKafkaPoll
	Poll       ConfigPoll        `yaml:"POLL"`
	Task       ConfigTask        `yaml:"TASK"`
	Properties map[string]string `yaml:"PROPERTIES" default:"EMPTY"`
}
type Config struct {
	Database string      `yaml:"DATABASE"`
	User     string      `yaml:"USER"`
	Password string      `yaml:"PASSWORD"`
	Host     string      `yaml:"HOST"`
	Port     int         `yaml:"PORT"`
	Kafka    ConfigKafka `yaml:"KAFKA"`
}

func (c *Config) GetKafkaOutputTable() string {
	return c.Kafka.Output.Table
}

func (config *Config) NewDefaultHistoryTableProvider() HistoryTableProvider {
	return (*DefaultHistoryTableProvider)(config)
}

func (config *Config) NewV130HistoryTableProvider() HistoryTableProvider {
	return (*V130HistoryTableProvider)(config)
}

type HistoryTableProvider interface {
	GetHistoryTable() string
	GetHistoryTableKey() string
	GetDeprecatedHistoryTable() string
}

type DefaultHistoryTableProvider Config
type V130HistoryTableProvider Config

// GetHistoryTable based on config file.
// Warning: Don't change it!
func (d *DefaultHistoryTableProvider) GetHistoryTable() string {
	cfg := (*Config)(d)
	return strings.Join([]string{
		HistoryTablePrefix,
		cfg.GetKafkaOutputTable(),
		d.GetHistoryTableKey(),
	}, CommonDelimiter)
}

func (d *DefaultHistoryTableProvider) GetDeprecatedHistoryTable() string {
	cfg := (*Config)(d)
	return strings.Join([]string{
		DeprecatedHistoryTablePrefix,
		cfg.GetKafkaOutputTable(),
		d.GetHistoryTableKey(),
	}, CommonDelimiter)
}

// Generate history table key based on config file.
// Warning: Don't change it!
func (d *DefaultHistoryTableProvider) GetHistoryTableKey() string {
	config := (*Config)(d)
	hasher := md5.New()
	hasher.Write([]byte(config.Kafka.Metadata.Schema))
	hasher.Write([]byte(config.Kafka.Output.Table))
	hasher.Write([]byte(config.Kafka.Input.Source.Topic))
	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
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
	hasher := md5.New()
	hasher.Write([]byte(config.Database))
	hasher.Write([]byte(config.Kafka.Metadata.Schema))
	hasher.Write([]byte(config.Kafka.Output.Table))
	hasher.Write([]byte(config.Kafka.Input.Source.Topic))
	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}

func validateConfigKafkaInput(input *ConfigKafkaInput) error {
	for _, col := range input.Option.Columns {
		if col.Name == "" {
			return errors.Errorf("NAME is missing for Kafka.Input.Columns")
		}
		if col.Type == "" {
			return errors.Errorf("TYPE is missing for Kafka.Input.Columns %s", col.Name)
		}
	}
	if input.LocalPort <= 0 || input.LocalPort >= 65536 {
		return errors.Errorf("Invalid config parameter 'Kafka.Input.LocalPort'")
	}
	return nil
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

func validateConfig(config *Config) error {
	port := config.Port
	if port <= 0 || port >= 65536 {
		return errors.Errorf("Invalid config parameter 'Port'")
	}
	err := validateConfigKafkaInput(&config.Kafka.Input)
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

func validateNode(v reflect.Value, t reflect.StructField) error {
	def := t.Tag.Get("default")
	switch v.Kind() {
	case reflect.Struct:
		if def == "" {
			for i := 0; i < v.NumField(); i++ {
				err := validateNode(v.Field(i), v.Type().Field(i))
				if err != nil {
					return err
				}
			}
		}
	case reflect.Slice:
		if def == "" && v.Len() == 0 {
			return errors.Errorf("missing %s", t.Name)
		}
	case reflect.String:
		if def == "" {
			if v.Len() == 0 {
				return errors.Errorf("missing %s", t.Name)
			}
		} else {
			if v.Len() == 0 {
				if def == "$hostname" {
					var err error
					def, err = os.Hostname()
					if err != nil {
						return util.ErrWrap(err, "Failed to get hostname")
					}
				}
				if def == "NULL" {
					v.SetString("")
				} else {
					v.SetString(def)
				}
			}
		}
	case reflect.Map:
		if def == "" && v.Len() == 0 {
			return errors.Errorf("missing map type %s", t.Name)
		}
	case reflect.Int, reflect.Int32, reflect.Int64:
		if v.Int() == 0 && def != "" {
			value, err := strconv.ParseInt(def, 10, 64)
			if err != nil {
				return err
			}
			v.SetInt(value)
		}
	default:
		if def != "" {
			return errors.Errorf("Unsupported type %s", v.Type())
		}
	}
	return nil
}

func ParseConfig(configFile string) (*Config, error) {
	var cfg *Config
	data, err := ioutil.ReadFile(configFile)
	if err != nil {
		return nil, util.ErrWrapf(err, "Failed to read config file \"%s\"", configFile)
	}

	version := ConfigVersion{}
	if err = yaml.Unmarshal(data, &version); err != nil {
		return nil, util.ErrWrapf(err, "Failed to parse config file \"%s\"", configFile)
	}

	if version.Version == nil || *version.Version == "1" {
		v1, err := ParseConfigV1(data)
		if err != nil {
			return nil, util.ErrWrapf(err, "Failed to parse config file \"%s\"", configFile)
		}
		cfg = BuildConfigFromV1(v1)
	} else if *version.Version == "2" {
		v2, err := ParseConfigV2(data)
		if err != nil {
			return nil, util.ErrWrapf(err, "Failed to parse config file \"%s\"", configFile)
		}
		cfg, err = BuildConfigFromV2(v2)
		if err != nil {
			return nil, util.ErrWrapf(err, "Failed to parse config file \"%s\"", configFile)
		}
	} else {
		return nil, errors.Errorf("Invalid version number %s", *version.Version)
	}
	err = validateConfig(cfg)
	if err != nil {
		return nil, err
	}
	return cfg, nil
}

func GetConfigKey(config *Config) string {
	hasher := md5.New()
	hasher.Write([]byte(config.Database))
	hasher.Write([]byte(config.Kafka.Metadata.Schema))
	hasher.Write([]byte(config.Kafka.Output.Table))
	hasher.Write([]byte(config.Kafka.Input.Source.Topic))
	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}
