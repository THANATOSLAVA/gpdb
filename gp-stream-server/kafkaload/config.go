package kafkaload

import (
	"io/ioutil"
	"reflect"
	"regexp"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pkg/errors"
	yaml "gopkg.in/yaml.v2"
)

var supportTypes = `(?i)^(((decimal\([0-9]{1,},[0-9]{1,}\)))|(text|bigint|bigserial|bool|box|cidr|circle|date||float|inet|int|interval|json|lseg|macaddr|money|path|point|polygon|real|serial|smallint|text|time|timetz|timestamp|timestamptz|uuid|xml)|(char|varchar|bit|varbit|interval)(\([0-9]{1,}\))?)(\[\])?$`

type Column struct {
	Name string
	Type string
}

type Config struct {
	Database string `yaml:"DATABASE"`
	User     string `yaml:"USER"`
	Host     string `yaml:"HOST"`
	Port     int    `yaml:"PORT"`
	Kafka    struct {
		Input struct {
			Source struct {
				Brokers string `yaml:"Brokers"`
				Topic   string
			} `yaml:"SOURCE"`
			Columns    []Column `yaml:"COLUMNS"`
			Format     string   `yaml:"FORMAT"`
			ErrorLimit int      `yaml:"ERROR_LIMIT"`
		} `yaml:"INPUT"`
		Output struct {
			Schema string `yaml:"SCHEMA" optional:"true"`
			Table  string `yaml:"TABLE"`
		} `yaml:"OUTPUT"`
	} `yaml:"KAFKA"`
}

func validateConfig(config interface{}) {
	values := reflect.ValueOf(config)
	types := reflect.TypeOf(config)

	for i := 0; i < values.NumField(); i++ {
		v := values.Field(i)
		t := types.Field(i)
		switch v.Kind() {
		case reflect.Struct:
			validateConfig(v.Interface())
		case reflect.Slice:
			if t.Tag.Get("optional") != "true" && v.Len() == 0 {
				gplog.Fatal(nil, "Failed to parse config file: missing %s", t.Name)
			}
		default:
			if t.Tag.Get("optional") != "true" && v.Interface() == reflect.Zero(t.Type).Interface() {
				gplog.Fatal(nil, "Failed to parse config file: missing %s", t.Name)
			}
		}
	}

	cfg, _ := config.(Config)
	for _, col := range cfg.Kafka.Input.Columns {
		if col.Type == "" {
			continue
		}

		matched, err := regexp.MatchString(supportTypes, col.Type)
		if err != nil || !matched {
			gplog.Fatal(errors.Errorf("config file have unsupported columns type: %s", col.Type), "")
		}
	}
}

func ParseConfig(configFile string) *Config {
	data, err := ioutil.ReadFile(configFile)
	if err != nil {
		gplog.Fatal(errors.Errorf("Failed to read config file \"%s\": %v", configFile, err), "")
	}

	config := Config{}
	if err = yaml.UnmarshalStrict([]byte(data), &config); err != nil {
		gplog.Fatal(errors.Errorf("Failed to parse config file \"%s\": %v", configFile, err), "")
	}

	validateConfig(config)
	return &config
}
