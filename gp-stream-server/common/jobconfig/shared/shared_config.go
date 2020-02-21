package shared

import (
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"

	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
)

// Meta valid value
const (
	FormatJSON = "JSON"
	TypeJSON   = "JSON"
	TypeJSONB  = "JSONB"
)

// error messages
var (
	ErrFormatInMetaInvalid       = fmt.Errorf("format in meta is invalid, only %v is supported", FormatJSON)
	ErrColumnTypeInMetaInvalid   = fmt.Errorf("column type in meta is invalid, only [%v | %v] is supported", TypeJSON, TypeJSONB)
	ErrColumnNumberInMetaInvalid = errors.New("column number in meta is invalid, must be one column")
)

type GreenplumConnection struct {
	Database string `yaml:"DATABASE"`
	User     string `yaml:"USER"`
	Password string `yaml:"PASSWORD"`
	Host     string `yaml:"HOST"`
	Port     int    `yaml:"PORT"`
}

type ConfigInput struct {
	Option     ConfigInputOption
	Filter     string `yaml:"FILTER" default:"NULL"`
	ErrorLimit string `yaml:"ERROR_LIMIT"`
}

// fields with default value can be not configured
type Column struct {
	Name string `yaml:"NAME"`
	Type string `yaml:"TYPE"`
}

type ConfigInputOption struct {
	Columns []Column `yaml:"COLUMNS" default:"EMPTY"`
	//Format is only used for V1
	Format          string `yaml:"FORMAT"`
	Location        int
	Meta            Meta `yaml:"META"`
	DelimitedOption struct {
		Delimiter string `yaml:"DELIMITER"`
	} `yaml:"DELIMITED_OPTION" default:"EMPTY"`
	AvroOption struct {
		SchemaURL string `yaml:"SCHEMA_REGISTRY_ADDR"`
	} `yaml:"AVRO_OPTION" default:"EMPTY"`
	//KeyValueOption is used for V2
	KeyValueOption struct {
		KeyOption   *ConfigInputOption
		ValueOption *ConfigInputOption
	}
	CustomOption struct {
		Name     string `yaml:"NAME"`
		ParamStr string `yaml:"PARAMSTR"`
	} `yaml:"CUSTOM_OPTION" default:"EMPTY"`
}

func (input *ConfigInput) Validate() error {
	for _, col := range input.Option.Columns {
		if col.Name == "" {
			return errors.Errorf("NAME is missing for Input.Columns")
		}
		if col.Type == "" {
			return errors.Errorf("TYPE is missing for Input.Columns %s", col.Name)
		}
	}

	return nil
}

type ColumnMap struct {
	Name       string `yaml:"NAME"`
	Expression string `yaml:"EXPRESSION"`
}

type ConfigOutput struct {
	Table           string      `yaml:"TABLE"`
	Schema          string      `yaml:"SCHEMA" default:"public"`
	Mode            string      `yaml:"MODE" default:"insert"`
	MatchColumns    []string    `yaml:"MATCH_COLUMNS" default:"EMPTY"`
	UpdateColumns   []string    `yaml:"UPDATE_COLUMNS" default:"EMPTY"`
	UpdateCondition string      `yaml:"UPDATE_CONDITION" default:"NULL"`
	Mapping         []ColumnMap `yaml:"MAPPING" default:"EMPTY"`
}

type ConfigMetadata struct {
	Schema string `yaml:"SCHEMA" default:"$Output.Schema"`
}

func ValidateNode(v reflect.Value, t reflect.StructField) error {
	def := t.Tag.Get("default")
	switch v.Kind() {
	case reflect.Struct:
		if def == "" {
			for i := 0; i < v.NumField(); i++ {
				err := ValidateNode(v.Field(i), v.Type().Field(i))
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

type ConfigCommonContainer interface {
	GetInput() *ConfigInput
	GetOutput() *ConfigOutput
	GetMetadata() *ConfigMetadata
}

// Meta is metadata for each data
type Meta struct {
	Columns []Column `yaml:"COLUMNS" default:"EMPTY"`
	Format  string   `yaml:"FORMAT"`
}

// Verify cheks the fields in Meta if is valid
// if not, an error is return
func (m *Meta) Verify() (err error) {
	if err = m.verifyFormat(); err != nil {
		return
	}
	err = m.verifyColumns()
	return
}

// verify Meta.Format
func (m *Meta) verifyFormat() (err error) {
	if !strings.EqualFold(m.Format, FormatJSON) {
		err = ErrFormatInMetaInvalid
	}
	m.Format = FormatJSON
	return
}

// verify Meta.Columns
func (m *Meta) verifyColumns() (err error) {
	if 1 != len(m.Columns) {
		err = ErrColumnNumberInMetaInvalid
		return
	}
	typ := &m.Columns[0].Type
	if !strings.EqualFold(*typ, TypeJSON) && !strings.EqualFold(*typ, TypeJSONB) {
		err = ErrColumnTypeInMetaInvalid
		return
	}
	*typ = strings.ToUpper(*typ)
	return
}
