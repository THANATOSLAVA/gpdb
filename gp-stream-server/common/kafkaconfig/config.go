package kafkaconfig

import (
	"crypto/md5"
	"encoding/hex"
	"io/ioutil"
	"math"
	"os"
	"reflect"
	"strconv"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pkg/errors"
	yaml "gopkg.in/yaml.v2"
)

const (
	HistoryTablePrefix = "gpkafka"
	CommonDelimiter    = "_"
)

const (
	DataLocationValue = iota
	DataLocationKey
	DataLocationKeyValue
)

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
	Columns         []Column `yaml:"COLUMNS" default:"EMPTY"`
	Format          string   `yaml:"FORMAT"`
	Location        int
	DelimitedOption struct {
		Delimiter string `yaml:"DELIMITER"`
	} `yaml:"DELIMITED_OPTION" default:"EMPTY"`
	AvroOption struct {
		SchemaURL string `yaml:"SCHEMA_REGISTRY_ADDR"`
	} `yaml:"AVRO_OPTION" default:"EMPTY"`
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
	Timeout   string `yaml:"TIMEOUT" default:"1000"`
	BatchSize string `yaml:"BATCHSIZE" default:"200"`
}

type ConfigKafkaMetadata struct {
	Schema string `yaml:"SCHEMA" default:"$Output.Schema"`
}

type ConfigKafkaCommit struct {
	MaxRow   string `yaml:"MAX_ROW" default:"0"`
	Interval string `yaml:"MINIMAL_INTERVAL" default:"0"`
}

type ConfigKafkaOutput struct {
	Table           string      `yaml:"TABLE"`
	Schema          string      `yaml:"SCHEMA" default:"public"`
	Mode            string      `yaml:"MODE" default:"insert"`
	MatchColumns    []string    `yaml:"MATCH_COLUMNS" default:"EMPTY"`
	UpdateColumns   []string    `yaml:"UPDATE_COLUMNS" default:"EMPTY"`
	UpdateCondition string      `yaml:"UPDATE_CONDITION" default:"NULL"`
	Mapping         []ColumnMap `yaml:"MAPPING" default:"EMPTY"`
	Filter          string      `yaml:"FILTER" default:"NULL"`
}

type ConfigKafkaInputSource struct {
	Brokers    string `yaml:"BROKERS"`
	Topic      string `yaml:"TOPIC"`
	Encryption bool   `yaml:"ENCRYPTION"`
}

type ConfigKafkaInput struct {
	Source        ConfigKafkaInputSource `yaml:"SOURCE"`
	Option        ConfigKafkaInputOption
	ErrorLimit    string `yaml:"ERROR_LIMIT"`
	LocalHostname string `yaml:"LOCAL_HOSTNAME" default:"$hostname"`
	LocalPort     string `yaml:"LOCAL_PORT" default:"8080"`
}
type ConfigTask struct {
	BatchSQL      string `yaml:"POST_BATCH_SQL" default:"NULL"`
	BatchInterval uint64 `yaml:"BATCH_INTERVAL"`
}
type ConfigKafka struct {
	Input      ConfigKafkaInput    `yaml:"INPUT"`
	Output     ConfigKafkaOutput   `yaml:"OUTPUT"`
	Commit     ConfigKafkaCommit   `yaml:"COMMIT"`
	Metadata   ConfigKafkaMetadata `yaml:"METADATA"`
	Poll       ConfigPoll          `yaml:"POLL"`
	Task       ConfigTask          `yaml:"TASK"`
	Properties map[string]string   `yaml:"PROPERTIES" default:"EMPTY"`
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

type HistoryTableProvider interface {
	GetHistoryTable(cfg *Config) string
}

type DefaultHistoryTableProvider int

func NewDefaultHistoryTableProvider() *DefaultHistoryTableProvider {
	return new(DefaultHistoryTableProvider)
}

func (d *DefaultHistoryTableProvider) GetHistoryTable(cfg *Config) string {
	if nil == cfg {
		return ""
	}
	return strings.Join([]string{HistoryTablePrefix, cfg.GetKafkaOutputTable(), GetConfigKey(cfg)}, CommonDelimiter)
}

func validateConfig(config *Config) {
	for _, col := range config.Kafka.Input.Option.Columns {
		if col.Name == "" {
			gplog.Fatal(errors.Errorf("NAME is missing for Kafka.Input.Columns"), "")
		}
		if col.Type == "" {
			gplog.Fatal(errors.Errorf("TYPE is missing for Kafka.Input.Columns %s", col.Name), "")
		}
	}

	localPort, err := strconv.Atoi(config.Kafka.Input.LocalPort)
	gplog.FatalOnError(err, "Invalid config parameter 'Kafka.Input.LocalPort'")
	if localPort <= 0 || localPort >= 65536 {
		gplog.Fatal(errors.Errorf("Invalid config parameter 'Kafka.Input.LocalPort'"), "")
	}

	port := config.Port
	if port <= 0 || port >= 65536 {
		gplog.Fatal(errors.Errorf("Invalid config parameter 'Port'"), "")
	}

	batchsize, err := strconv.Atoi(config.Kafka.Poll.BatchSize)
	gplog.FatalOnError(err, "Invalid config parameter 'Kafka.Poll.BatchSize'")
	if batchsize < 0 || batchsize >= math.MaxInt32 {
		gplog.Fatal(errors.Errorf("Invalid config parameter 'Kafka.Poll.BatchSize'"), "")
	}

	polltimeout, err := strconv.ParseInt(config.Kafka.Poll.Timeout, 10, 64)
	gplog.FatalOnError(err, "Invalid config parameter 'Kafka.Poll.Timeout'")
	if polltimeout < 100 || polltimeout >= math.MaxInt32 {
		gplog.Fatal(errors.Errorf("Invalid config parameter 'Kafka.Poll.Timeout'"), "")
	}

	maxRow := int64(0)
	if config.Kafka.Commit.MaxRow != "0" {
		maxRow, err = strconv.ParseInt(config.Kafka.Commit.MaxRow, 10, 64)
		gplog.FatalOnError(err, "Invalid config parameter 'Kafka.Commit.Max_row'")
		if maxRow < 0 || maxRow >= math.MaxInt64 {
			gplog.Fatal(errors.Errorf("Invalid config parameter 'Kafka.Commit.Max_row'"), "")
		}
	}

	interval := int64(0)
	if config.Kafka.Commit.Interval != "0" {
		interval, err = strconv.ParseInt(config.Kafka.Commit.Interval, 10, 64)
		gplog.FatalOnError(err, "Invalid config parameter 'Kafka.Commit.Interval'")
		if interval < 0 || interval >= math.MaxInt64 {
			gplog.Fatal(errors.Errorf("Invalid config parameter 'Kafka.Commit.Interval'"), "")
		}

		if polltimeout > interval {
			gplog.Debug("'Kafka.Poll.Timeout' is bigger than 'Kafka.Commit.Interval'")
			config.Kafka.Poll.Timeout = config.Kafka.Commit.Interval
		}
	}

	if maxRow == 0 && interval == 0 {
		gplog.Fatal(errors.Errorf("Must specify non-zero value for at least one of 'Kafka.Commit.Max_row' and 'Kafka.Commit.Interval'"), "")
	}

	if maxRow != 0 && maxRow < int64(batchsize) {
		gplog.Fatal(errors.Errorf("'Kafka.Poll.BatchSize' is bigger than 'Kafka.Commit.Max_row'"), "")
	}

	if config.Kafka.Input.Option.Format == "DELIMITED" {
		if config.Kafka.Input.Option.DelimitedOption.Delimiter == "" {
			gplog.Fatal(errors.Errorf("Delimited formatter need 'DELIMITER' config"), "")
		}
	}
}

func validateNode(v reflect.Value, t reflect.StructField) {
	def := t.Tag.Get("default")
	switch v.Kind() {
	case reflect.Struct:
		if def == "" {
			for i := 0; i < v.NumField(); i++ {
				validateNode(v.Field(i), v.Type().Field(i))
			}
		}
	case reflect.Slice:
		if def == "" && v.Len() == 0 {
			gplog.Fatal(nil, "Failed to parse config file: missing %s", t.Name)
		}
	case reflect.String:
		if def == "" {
			if v.Len() == 0 {
				gplog.Fatal(nil, "Failed to parse config file: missing %s", t.Name)
			}
		} else {
			if v.Len() == 0 {
				if def == "$hostname" {
					var err error
					def, err = os.Hostname()
					gplog.FatalOnError(err, "Failed to get hostname")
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
			gplog.Fatal(nil, "Failed to parse config file: missing map type %s", t.Name)
		}
	default:
		if def != "" {
			gplog.Fatal(nil, "Unsupported type %s", v.Type())
		}
	}
}

func ParseConfig(configFile string) *Config {
	data, err := ioutil.ReadFile(configFile)
	if err != nil {
		gplog.Fatal(errors.Errorf("Failed to read config file \"%s\": %v", configFile, err), "")
	}

	version := ConfigVersion{}
	if err = yaml.Unmarshal(data, &version); err != nil {
		gplog.Fatal(errors.Errorf("Failed to get config version"), "")
	}

	if version.Version == nil || *version.Version == "1" {
		v1 := ParseConfigV1(data)
		cfg := BuildConfigFromV1(v1)
		validateConfig(cfg)
		return cfg
	}

	if *version.Version == "2" {
		v2 := ParseConfigV2(data)
		cfg := BuildConfigFromV2(v2)
		validateConfig(cfg)
		return cfg
	}

	gplog.Fatal(errors.Errorf("Invalid version number %s", *version.Version), "")

	return nil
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
