package kafkaconfig

import (
	"reflect"
	"strings"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pkg/errors"
	yaml "gopkg.in/yaml.v2"
)

var _ shared.Serializable = (*ConfigV2)(nil)

// errors
var errorBothOutputAndOutputs = errors.New("only one of OUTPUT and OUTPUTS can be configured")

type KafkaInputV2 struct {
	Source      ConfigKafkaSource               `yaml:"SOURCE,omitempty"`
	Transformer *shared.ConfigTransformer       `yaml:"TRANSFORMER,omitempty"`
	Key         *shared.ConfigInputOption       `yaml:"KEY,omitempty"`
	Value       *shared.ConfigInputOption       `yaml:"VALUE,omitempty"`
	Meta        *shared.Meta                    `yaml:"META,omitempty"`
	Header      *shared.ConfigHeaderInputOption `yaml:"HEADER,omitempty"`
	Filter      string                          `yaml:"FILTER,omitempty" default:"NULL"`
	Encoding    string                          `yaml:"ENCODING,omitempty" default:"UTF8"`
	ErrorLimit  string                          `yaml:"ERROR_LIMIT,omitempty"`
	ReadBuffer  int                             `yaml:"READ_BUFFER,omitempty"`
}

type KafkaV2 struct {
	Input      KafkaInputV2                    `yaml:"INPUT,omitempty"`
	Output     shared.ConfigGreenplumOutput    `yaml:"OUTPUT,omitempty"`
	OutPuts    []*shared.ConfigGreenplumOutput `yaml:"OUTPUTS,omitempty" default:"EMPTY"`
	Commit     ConfigKafkaCommit               `yaml:"COMMIT,omitempty"`
	Metadata   shared.ConfigMetadata           `yaml:"METADATA,omitempty"`
	Poll       shared.ConfigPoll               `yaml:"POLL,omitempty"`
	Task       ConfigTask                      `yaml:"TASK,omitempty"`
	Properties map[string]string               `yaml:"PROPERTIES,omitempty" default:"EMPTY"`
}

type ConfigV2 struct {
	Database string                `yaml:"DATABASE,omitempty"`
	User     string                `yaml:"USER,omitempty"`
	Password *string               `yaml:"PASSWORD,omitempty"`
	Host     string                `yaml:"HOST,omitempty"`
	Port     int                   `yaml:"PORT,omitempty"`
	Version  string                `yaml:"VERSION,omitempty"`
	Kafka    KafkaV2               `yaml:"KAFKA,omitempty"`
	Schedule shared.ConfigSchedule `yaml:"SCHEDULE,omitempty"`
	Alert    shared.ConfigAlert    `yaml:"ALERT,omitempty"`
}

func (c *ConfigV2) Serialize() (string, error) {
	if bs, err := yaml.Marshal(c); err != nil {
		return "", err
	} else {
		return string(bs), nil
	}
}

func ParseConfigV2(data []byte) (*ConfigV2, error) {
	var (
		config = ConfigV2{}
		err    error
	)
	if err = yaml.UnmarshalStrict(data, &config); err != nil {
		return nil, err
	}
	v := reflect.ValueOf(&config).Elem()
	if err = shared.ValidateNode(v, reflect.StructField{}); err != nil {
		return nil, err
	}
	if config.Kafka.Metadata.Schema == "$Output.Schema" {
		config.Kafka.Metadata.Schema = config.Kafka.Output.Schema
	}

	if key := config.Kafka.Input.Key; key != nil {
		if len(key.Columns) == 0 {
			return nil, errors.Errorf("Columns definition for key is required in version 2")
		}
		key.Format = strings.ToUpper(key.Format)
	}
	if value := config.Kafka.Input.Value; value != nil {
		if len(value.Columns) == 0 {
			return nil, errors.Errorf("Columns definition for value is required in version 2")
		}
		value.Format = strings.ToUpper(value.Format)
	}
	if meta := config.Kafka.Input.Meta; meta != nil {
		err = meta.Verify()
	}
	if header := config.Kafka.Input.Header; header != nil {
		if len(header.Columns) == 0 {
			return nil, errors.Errorf("Columns definition for header is required in version 2")
		}
		header.Format = strings.ToUpper(header.Format)
	}
	if buffer := config.Kafka.Input.ReadBuffer; buffer < 0 {
		return nil, errors.Errorf("READ_BUFFER can't be negative")
	}
	return &config, err
}

func BuildConfigFromV2(v2 *ConfigV2) (cc *ForeignSourceJobConfig, err error) {
	c := &ForeignSourceJobConfig{}
	c.DBConnection.Database = v2.Database
	c.DBConnection.Host = v2.Host
	c.DBConnection.Port = v2.Port
	c.DBConnection.User = v2.User
	if v2.Password == nil {
		c.DBConnection.Password = ""
	} else {
		c.DBConnection.Password = *v2.Password
	}

	c.Commit = v2.Kafka.Commit
	c.Metadata = v2.Kafka.Metadata
	if v2.Kafka.Output.Table != "" {
		c.Output = &v2.Kafka.Output
		if v2.Kafka.OutPuts != nil {
			return nil, errorBothOutputAndOutputs
		}
	} else {
		c.Outputs = v2.Kafka.OutPuts
	}
	c.Poll = v2.Kafka.Poll
	c.Task = v2.Kafka.Task
	c.Properties = v2.Kafka.Properties
	c.Source = v2.Kafka.Input.Source
	c.Schedule = v2.Schedule
	c.Alert = v2.Alert

	input := &c.Input
	input.Encoding = v2.Kafka.Input.Encoding
	input.ErrorLimit, err = shared.NewErrorLimit(v2.Kafka.Input.ErrorLimit)
	if err != nil {
		return
	}
	input.Filter = v2.Kafka.Input.Filter
	input.ReadBuffer = v2.Kafka.Input.ReadBuffer

	var (
		key    = v2.Kafka.Input.Key
		value  = v2.Kafka.Input.Value
		meta   = v2.Kafka.Input.Meta
		header = v2.Kafka.Input.Header
	)

	if key == nil && value == nil {
		return nil, errors.Errorf("Must specify either Key or Value under KAFKA.INPUT")
	}
	if key != nil && value != nil {
		if key.Format == "CSV" || value.Format == "CSV" {
			return nil, errors.Errorf("CSV is not supported when key and value are both speicified")
		}
	}

	if input.Key, err = shared.NewSourceDataFormatterFromConfigInputOption(key); err != nil {
		return
	}
	if input.Value, err = shared.NewSourceDataFormatterFromConfigInputOption(value); err != nil {
		return
	}
	if input.Meta, err = shared.NewSourceDataFormatterFromConfigInputOption((*shared.ConfigInputOption)(meta)); err != nil {
		return
	}
	if header != nil {
		if input.Header, err = shared.NewSourceDataFormatterFromConfigInputOption(&header.ConfigInputOption); err != nil {
			return
		}
		input.BinaryHeaders = header.BinaryHeaders
	}

	input.Transformer = v2.Kafka.Input.Transformer
	cc = c
	return
}

func BuildV2FromConfig(source *ForeignSourceJobConfig) (v2 *ConfigV2, err error) {
	var (
		conn     = source.DBConnection
		password *string
	)
	if len(conn.Password) == 0 {
		password = nil
	} else {
		password = &(conn.Password)
	}

	var (
		key    *shared.ConfigInputOption
		value  *shared.ConfigInputOption
		meta   *shared.Meta
		header *shared.ConfigHeaderInputOption
	)
	if sk := source.Input.Key; sk != nil && !reflect.ValueOf(sk).IsNil() {
		key = buildConfigInputOptionFromSourceDataFormatter(sk)
	}
	if sv := source.Input.Value; sv != nil && !reflect.ValueOf(sv).IsNil() {
		value = buildConfigInputOptionFromSourceDataFormatter(sv)
	}
	if sm := source.Input.Meta; sm != nil && !reflect.ValueOf(sm).IsNil() {
		meta = (*shared.Meta)(buildConfigInputOptionFromSourceDataFormatter(sm))
	}
	if sh := source.Input.Header; sh != nil && !reflect.ValueOf(sh).IsNil() {
		cio := buildConfigInputOptionFromSourceDataFormatter(sh)
		header = &shared.ConfigHeaderInputOption{
			ConfigInputOption: *cio,
			BinaryHeaders:     source.Input.BinaryHeaders,
		}
	}

	input := KafkaInputV2{
		Source:      source.Source,
		Transformer: source.Input.Transformer,
		Key:         key,
		Value:       value,
		Meta:        meta,
		Header:      header,
		Filter:      source.GetFilter(),
		Encoding:    source.GetEncoding(),
		ErrorLimit:  source.GetErrLimit(),
		ReadBuffer:  source.Input.ReadBuffer,
	}

	var output shared.ConfigGreenplumOutput
	if source.Output != nil {
		output = *(source.Output)
	}

	v2 = &ConfigV2{
		Database: conn.Database,
		User:     conn.User,
		Password: password,
		Host:     conn.Host,
		Port:     conn.Port,
		Version:  shared.Version2.String(),
		Kafka: KafkaV2{
			Input:      input,
			Output:     output,
			OutPuts:    source.Outputs,
			Commit:     source.Commit,
			Metadata:   source.Metadata,
			Poll:       source.Poll,
			Task:       source.Task,
			Properties: source.Properties,
		},
		Schedule: source.Schedule,
		Alert:    source.Alert,
	}
	return
}

func buildConfigInputOptionFromSourceDataFormatter(source shared.SourceDataFormatter) (target *shared.ConfigInputOption) {
	target = &shared.ConfigInputOption{
		Columns: source.GetColumns(),
	}
	switch f := source.(type) {
	case *shared.DelimitedSourceDataFormat:
		target.Format = "DELIMITED"
		target.DelimitedOption = struct {
			Delimiter string `yaml:"DELIMITER,omitempty"`
			EolPrefix string `yaml:"EOL_PREFIX,omitempty"`
			Quote     string `yaml:"QUOTE,omitempty"`
			Escape    string `yaml:"ESCAPE,omitempty"`
		}{
			Delimiter: f.Delimiter,
			EolPrefix: f.EolPrefix,
			Quote:     f.Quote,
			Escape:    f.Escape,
		}
	case *shared.CSVSourceDataFormat:
		target.Format = "CSV"
		target.CSVOption = struct {
			Delimiter         string `yaml:"DELIMITER,omitempty" default:","`
			Quote             string `yaml:"QUOTE,omitempty" default:"EMPTY"`
			Null              string `yaml:"NULL_STRING,omitempty" default:"EMPTY_STRING"`
			Escape            string `yaml:"ESCAPE,omitempty" default:"EMPTY"`
			ForceNotNull      string `yaml:"FORCE_NOT_NULL,omitempty" default:"EMPTY"`
			NewLine           string `yaml:"NEWLINE,omitempty" default:"EMPTY"`
			FillMissingFields bool   `yaml:"FILL_MISSING_FIELDS,omitempty"`
			Header            bool   `yaml:"HEADER,omitempty"`
			FormatJob         string
		}{
			Delimiter:         f.Delimiter,
			Quote:             f.Quote,
			Null:              f.Null,
			Escape:            f.Escape,
			ForceNotNull:      f.ForceNotNull,
			NewLine:           f.NewLine,
			FillMissingFields: f.FillMissingFields,
			Header:            f.Header,
			FormatJob:         f.FormatJob,
		}
	case *shared.AvroSourceDataFormat:
		target.Format = "AVRO"
		target.AvroOption = struct {
			SchemaURL              string `yaml:"SCHEMA_REGISTRY_ADDR,omitempty"`
			BytesToBase64          bool   `yaml:"BYTES_TO_BASE64,omitempty"`
			IgnoreDeserializeError bool   `yaml:"IGNORE_DESERIALIZE_ERROR,omitempty"`
			SchemaPathOnGpdb       string `yaml:"SCHEMA_PATH_ON_GPDB,omitempty"`
			SchemaCaOnGpdb         string `yaml:"SCHEMA_CA_ON_GPDB,omitempty"`
			SchemaCertOnGpdb       string `yaml:"SCHEMA_CERT_ON_GPDB,omitempty"`
			SchemaKeyOnGpdb        string `yaml:"SCHEMA_KEY_ON_GPDB,omitempty"`
			SchemaMinTlsVersion    string `yaml:"SCHEMA_MIN_TLS_VERSION,omitempty"`
			ShadowPasswd           bool   `yaml:"SHADOW_PASSWD,omitempty"`
		}{
			SchemaURL:              f.SchemaURL,
			BytesToBase64:          f.BytesToBase64,
			IgnoreDeserializeError: f.IgnoreDeserializeError,
			SchemaPathOnGpdb:       f.SchemaPathOnGpdb,
			SchemaCaOnGpdb:         f.SchemaCaOnGpdb,
			SchemaCertOnGpdb:       f.SchemaCertOnGpdb,
			SchemaKeyOnGpdb:        f.SchemaKeyOnGpdb,
			SchemaMinTlsVersion:    f.SchemaMinTlsVersion,
			ShadowPasswd:           f.ShadowPasswd,
		}
	case *shared.JSONSourceDataFormat:
		if f.IsJsonl {
			target.Format = "JSONL"
			target.JSONLOption = struct {
				NewLine string `yaml:"NEWLINE,omitempty" default:"\n"`
			}{
				NewLine: f.NewLine,
			}
		} else {
			target.Format = "JSON"
		}
	case *shared.BinarySourceDataFormat:
		target.Format = "BINARY"
	case *shared.ProtobufSourceDataFormat:
		target.Format = "PROTOBUF"
	case *shared.CustomSourceDataFormat:
		target.Format = "CUSTOM"
		target.CustomOption = struct {
			Name     string `yaml:"NAME,omitempty"`
			ParamStr string `yaml:"PARAMSTR,omitempty"`
		}{
			Name:     f.Name,
			ParamStr: f.Param,
		}
	}
	return
}
