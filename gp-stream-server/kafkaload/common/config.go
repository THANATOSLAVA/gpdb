package common

import (
	"io/ioutil"
	"math"
	"os"
	"reflect"
	"strconv"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pkg/errors"
	yaml "gopkg.in/yaml.v2"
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

const DataLocationValue = 0
const DataLocationKey = 1
const DataLocationKeyValue = 2

type FormatOption struct {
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
		KeyOption   *FormatOption
		ValueOption *FormatOption
	}
	CustomOption struct {
		Name     string `yaml:"NAME"`
		ParamStr string `yaml:"PARAMSTR"`
	} `yaml:"CUSTOM_OPTION" default:"EMPTY"`
}

type ConfigDebug struct {
	KafkaPollTimeout   string `yaml:"KAFKA_POLL_TIMEOUT" default:"1000"`
	KafkaPollBatchSize string `yaml:"KAFKA_POLL_BATCHSIZE" default:"200"`
}

type ConfigKafkaMetadata struct {
	Schema string `yaml:"SCHEMA" default:"$Output.Schema"`
}

type ConfigKafkaCommit struct {
	MaxRow   string `yaml:"MAX_ROW" default:"0"`
	Interval string `yaml:"MINIMAL_INTERVAL" default:"0"`
}

type ConfigKafkaOutput struct {
	Table   string      `yaml:"TABLE"`
	Schema  string      `yaml:"SCHEMA" default:"public"`
	Mapping []ColumnMap `yaml:"MAPPING" default:"EMPTY"`
}

type Config struct {
	Database string `yaml:"DATABASE"`
	User     string `yaml:"USER"`
	Host     string `yaml:"HOST"`
	Port     int    `yaml:"PORT"`
	Kafka    struct {
		Input struct {
			Source struct {
				Brokers string `yaml:"BROKERS"`
				Topic   string `yaml:"TOPIC"`
			} `yaml:"SOURCE"`
			Option        FormatOption
			ErrorLimit    string `yaml:"ERROR_LIMIT"`
			LocalHostname string `yaml:"LOCAL_HOSTNAME" default:"$hostname"`
			LocalPort     string `yaml:"LOCAL_PORT" default:"8080"`
		} `yaml:"INPUT"`
		Output   ConfigKafkaOutput   `yaml:"OUTPUT"`
		Commit   ConfigKafkaCommit   `yaml:"COMMIT"`
		Metadata ConfigKafkaMetadata `yaml:"METADATA"`
	} `yaml:"KAFKA"`
	Debug ConfigDebug `yaml:"DEBUG"`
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

	batchsize, err := strconv.Atoi(config.Debug.KafkaPollBatchSize)
	gplog.FatalOnError(err, "Invalid config parameter 'Debug.KafkaPollBatchSize'")
	if batchsize < 0 || batchsize >= math.MaxInt32 {
		gplog.Fatal(errors.Errorf("Invalid config parameter 'Debug.KafkaPollBatchSize'"), "")
	}

	polltimeout, err := strconv.ParseInt(config.Debug.KafkaPollTimeout, 10, 64)
	gplog.FatalOnError(err, "Invalid config parameter 'Debug.KafkaPollTimeout'")
	if polltimeout < 100 || polltimeout >= math.MaxInt32 {
		gplog.Fatal(errors.Errorf("Invalid config parameter 'Debug.KafkaPollTimeout'"), "")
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
			gplog.Debug("'Debug.KafkaPollTimeout' is bigger than 'Kafka.Commit.Interval'")
			config.Debug.KafkaPollTimeout = config.Kafka.Commit.Interval
		}
	}

	if maxRow == 0 && interval == 0 {
		gplog.Fatal(errors.Errorf("Must specify non-zero value for at least one of 'Kafka.Commit.Max_row' and 'Kafka.Commit.Interval'"), "")
	}

	if maxRow != 0 && maxRow < int64(batchsize) {
		gplog.Fatal(errors.Errorf("'Debug.KafkaPollBatchSize' is bigger than 'Kafka.Commit.Max_row'"), "")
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
				v.SetString(def)
			}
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
