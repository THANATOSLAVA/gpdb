package kafkaload

import (
	"io/ioutil"
	"os"
	"reflect"
	"regexp"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pkg/errors"
	yaml "gopkg.in/yaml.v2"
)

var supportTypes = `(?i)^(((decimal\([0-9]{1,},[0-9]{1,}\)))|(text|bigint|bigserial|bool|box|cidr|circle|date|float|inet|int|interval|json|lseg|macaddr|money|path|point|polygon|real|serial|smallint|text|time|timetz|timestamp|timestamptz|uuid|xml)|(char|varchar|bit|varbit|interval)(\([0-9]{1,}\))?)(\[\])?$`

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
			Columns       []Column `yaml:"COLUMNS"`
			Format        string   `yaml:"FORMAT"`
			ErrorLimit    string   `yaml:"ERROR_LIMIT"`
			LocalHostname string   `yaml:"LOCAL_HOSTNAME" default:"$hostname"`
			LocalPort     string   `yaml:"LOCAL_PORT" default:"8080"`
		} `yaml:"INPUT"`
		Output struct {
			Table  string `yaml:"TABLE"`
			Schema string `yaml:"SCHEMA" default:"public"`
		} `yaml:"OUTPUT"`
	} `yaml:"KAFKA"`
}

func validateNode(v reflect.Value, t reflect.StructField) {
	def := t.Tag.Get("default")
	switch v.Kind() {
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			validateNode(v.Field(i), v.Type().Field(i))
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

func validateColumnTypes(config *Config) {
	for _, col := range config.Kafka.Input.Columns {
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

	v := reflect.ValueOf(&config).Elem()
	validateNode(v, reflect.StructField{})
	validateColumnTypes(&config)

	return &config
}
