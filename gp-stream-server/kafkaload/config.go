package kafkaload

import (
	"io/ioutil"
	"reflect"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pkg/errors"
	yaml "gopkg.in/yaml.v2"
)

type Column struct {
	Name string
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
			Table string `yaml:"TABLE"`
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
