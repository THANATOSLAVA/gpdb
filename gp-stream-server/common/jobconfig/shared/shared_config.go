package shared

import (
	"bytes"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/util"

	"github.com/pkg/errors"
)

// Meta valid value
const (
	FormatJSON   = "JSON"
	TypeJSON     = "JSON"
	TypeJSONB    = "JSONB"
	TypeGP_JSONB = "GP_JSONB"
	TypeGP_JSON  = "GP_JSON"
)

// fallback reset offset
const (
	FallbackEarliest = "earliest"
	FallbackLatest   = "latest"
)

// Commit consistency mode
const (
	ConsistencyStrong  = "strong"
	ConsistencyAtLeast = "at-least"
	ConsistencyAtMost  = "at-most"
	ConsistencyNone    = "none"
	ConsistencyEmpty   = ""
)

// Mode
const (
	ModeInsert = "insert"
	ModeUpdate = "update"
	ModeMerge  = "merge"
)

// error limit
const (
	defaultErrorLimitString = "0"
)

// schema
const (
	DefaultSchemaName = "public"
)

const (
	// KeywordIgnored is used when data source contains columns that
	// are not used in loading anyway
	KeywordIgnored = "__IGNORED__"
)

// error messages
var (
	ErrFormatInMetaInvalid       = fmt.Errorf("format in meta is invalid, only %v is supported", FormatJSON)
	ErrColumnTypeInMetaInvalid   = fmt.Errorf("column type in meta is invalid, only [%v | %v] is supported", TypeJSON, TypeJSONB)
	ErrColumnNumberInMetaInvalid = errors.New("column number in meta is invalid, must be one column")
	ErrUnknownMode               = errors.New("unknown mode type")
	ErrLimitInvalid              = errors.New("error limit is invalid, can not be value 1")
	ErrorUnknownDataFormat       = errors.New("unknown data format")
	ErrInvalidTypeForJSON        = errors.New("Invalid type for JSON format")
	ErrMissingMatchColumns       = errors.New("missing match columns in update/merge mode")
	ErrOneSchemaOnly             = errors.New("only one of 'SCHEMA_REGISTRY_ADDR' and 'SCHEMA_PATH_ON_GPDB' can be set for each 'AVRO_OPTION'")
	ErrParamOptionTooLong        = errors.New("options must be less than 64 characters")
	ErrorBothOutputAndOutputs    = errors.New("only one of OUTPUT and OUTPUTS can be configured")

	ErrMaxCountOrIntervalInvalid        = errors.New("batch max count or interval can not be less than 0")
	ErrRecoverNeedFailingBatch          = errors.New("recover requires save failing batch to be enabled")
	ErrPartitionRangeFormatInvalid      = errors.New("invalid partition range format")
	ErrPartitionRangeIndexInvalid       = errors.New("invalid partition range index")
	ErrPartitionNumberInvalid           = errors.New("invalid partition number")
	ErrInvalidIdleDuration              = errors.New("invalid idle duration, must be -1, 0, or positive number")
	ErrConsistencyModeInvalid           = errors.New("invalid consistency mode")
	ErrStrongConsistencyInvalidForQueue = errors.New("consistency:strong is not supported for rabbitmq queue job")
	ErrFallbackOffsetInvalid            = errors.New("invalid fallback reset offset option")
)

var MissItemAcceptableList = map[string]struct{}{
	"ErrorLimit":     struct{}{},
	"Encoding":       struct{}{},
	"Partitions":     struct{}{},
	"Consistency":    struct{}{},
	"FallbackOffset": struct{}{},
	"Table":          struct{}{},
	"Queue":          struct{}{},
	"Stream":         struct{}{},
	"Command":        struct{}{},
	"Workdir":        struct{}{},
	"OnInit":         struct{}{},
}

// GreenplumConnection represents gpdb connection information
type GreenplumConnection struct {
	Database string `yaml:"DATABASE"`
	User     string `yaml:"USER"`
	Password string `yaml:"PASSWORD"`
	Host     string `yaml:"HOST"`
	Port     int    `yaml:"PORT"`
}

type AvroFormatOpts struct {
	SchemaURL              string
	SchemaCaOnGpdb         string
	SchemaCertOnGpdb       string
	SchemaKeyOnGpdb        string
	SchemaMinTlsVersion    string
	SourceColumnName       string
	BytesToBase64          bool
	IgnoreDeserializeError bool
	SchemaPathOnGpdb       string
}

type CSVFormatOpts struct {
	Delimiter         string
	Quote             string
	Null              string
	Escape            string
	ForceNotNull      string
	NewLine           string
	FillMissingFields bool
	Header            bool
	FormatJob         string
}

const (
	// KeywordShadow is keyword to decrypt
	KeywordShadow = "SHADOW:"
)

// IsPasswordShadowed return true if password is shadowed.
func (gc *GreenplumConnection) IsPasswordShadowed() bool {
	return strings.HasPrefix(gc.Password, KeywordShadow)
}

// GetPassword returns db password without shadow prefix
func (gc *GreenplumConnection) GetPassword() (pwd string) {
	if gc.IsPasswordShadowed() {
		pwd = strings.TrimPrefix(gc.Password, KeywordShadow)
	} else {
		pwd = gc.Password
	}
	return
}

// SetPassword replace db password with newPwd.
func (gc *GreenplumConnection) SetPassword(newPwd string) {
	gc.Password = newPwd
}

// NewAvroFormat returns an avro format
func NewAvroFormat(opts *AvroFormatOpts) (af *AvroFormat, err error) {
	if len(opts.SchemaURL) > 0 && len(opts.SchemaPathOnGpdb) > 0 {
		err = ErrOneSchemaOnly
		return
	}
	return &AvroFormat{
		SourceColumnName:       opts.SourceColumnName,
		SchemaURL:              opts.SchemaURL,
		BytesToBase64:          opts.BytesToBase64,
		IgnoreDeserializeError: opts.IgnoreDeserializeError,
		SchemaPathOnGpdb:       opts.SchemaPathOnGpdb,
		SchemaCaOnGpdb:         opts.SchemaCaOnGpdb,
		SchemaCertOnGpdb:       opts.SchemaCertOnGpdb,
		SchemaKeyOnGpdb:        opts.SchemaKeyOnGpdb,
		SchemaMinTlsVersion:    opts.SchemaMinTlsVersion,
		columns:                newSingleColumns(opts.SourceColumnName, "JSON"),
	}, nil
}

// NewBinaryFormat returns a new binary format
func NewBinaryFormat(sourceColumnName string) (bf *BinaryFormat, err error) {
	return &BinaryFormat{
		SourceColumnName: sourceColumnName,
		columns:          newSingleColumns(sourceColumnName, "BYTEA"),
	}, nil
}

// NewCSVFormat returns a new CSV format
func NewCSVFormat(columns []Column, opts *CSVFormatOpts) (cf *CSVFormat, err error) {
	if columns == nil {
		columns = make([]Column, 0)
	}
	format := &CSVFormat{
		Columns:           columns,
		Delimiter:         opts.Delimiter,
		Quote:             opts.Quote,
		Null:              opts.Null,
		Escape:            opts.Escape,
		ForceNotNull:      opts.ForceNotNull,
		NewLine:           opts.NewLine,
		FillMissingFields: opts.FillMissingFields,
		Header:            opts.Header,
		FormatJob:         opts.FormatJob,
	}
	err = format.Validate()
	if err != nil {
		return nil, err
	}
	return format, nil
}

// NewProtobufFormat returns a new protobuf format
// TODO: two NewxxxFormt and structure in format and share, rename them
func NewProtobufFormat(columns []Column) (cf *ProtobufFormat, err error) {
	return &ProtobufFormat{
		Columns: columns,
	}, nil
}

// NewDelimitedFormat returns a new delimited format
func NewDelimitedFormat(columns []Column, delimiter string, eol string, quote string, escape string) (df *DelimitedFormat, err error) {
	if delimiter == "" {
		err = errors.Errorf("Delimited formatter need 'DELIMITER' config")
	} else {
		// when parse v2 config, if columns is empty, the columns we get here will be nil
		// but when parsing v3 config, will get a slice which length is 0
		// this will cause the test case fail when we try to compare v2 and v3 config, even they are same
		if columns == nil {
			columns = []Column{}
		}
		df = &DelimitedFormat{
			Columns:   columns,
			Delimiter: delimiter,
			EolPrefix: eol,
			Escape:    escape,
			Quote:     quote,
		}
	}
	return
}

// NewJSONFormat returns a new JSON format
func NewJSONFormat(columnName, columnType string, isJsonl bool, newLine string) (jf *JSONFormat, err error) {
	if columnType == "" {
		columnType = TypeJSON
	} else {
		/*
		 * Support JSON,JSONB,GP_JSONB, GP_JSON types.
		 * JSON and JSONB are greenplum internal types.
		 * GP_JSON and GP_JSONB are created by dataflow
		 * extension. They will keep the ill-formed unicode
		 * encoding sequences in the json object instead
		 * of reporting error directly, this is good for
		 * stream loading.
		 */
		columnType = strings.ToUpper(columnType)
		switch columnType {
		case TypeJSON:
		case TypeJSONB:
		case TypeGP_JSONB:
		case TypeGP_JSON:
		default:
			return nil, ErrInvalidTypeForJSON
		}
	}
	return &JSONFormat{
		Column: Column{
			Name: columnName,
			Type: columnType,
		},
		columns: newSingleColumns(columnName, columnType),
		IsJsonl: isJsonl,
		NewLine: newLine,
	}, nil
}

// PostgresNameDataLength is the maximum length of an identifier in postgres and gpdb.
// This limits the option length of custom formatter.
const PostgresNameDataLength = 64

const (
	PhaseKey                = 0
	PhaseEqualSign          = 1
	PhaseInQuote            = 2
	PhaseCommaOrEscapeQuote = 3
)

func ParseCustomParamString(param string) ([]string, error) {
	param = strings.TrimSpace(param)
	options := []string{}
	if len(param) == 0 {
		// Empty param string, returns empty array, not nil
		return options, nil
	}
	phase := PhaseKey
	buf := bytes.Buffer{}
	quoteChar := 'c'
	for i, r := range param {
		switch phase {
		case PhaseKey:
			if !unicode.IsPrint(r) || r == ' ' {
				continue
			}
			if r == '"' || r == ',' {
				return nil, fmt.Errorf("unexpected %c at %v", r, i)
			}
			if r == '=' {
				if buf.Len() == 0 {
					return nil, fmt.Errorf("missing key at %v", i)
				}
				phase++
			}
			buf.WriteRune(r)
		case PhaseEqualSign:
			if r != '"' && r != '\'' {
				return nil, fmt.Errorf("expect single/double quote at %v", i)
			}
			quoteChar = r
			phase++
			buf.WriteRune(r)
		case PhaseInQuote:
			if r == quoteChar {
				phase++
			}
			buf.WriteRune(r)
		case PhaseCommaOrEscapeQuote:
			if r == quoteChar {
				// Escape quote
				phase = PhaseInQuote
				// We need to have double quote twice for SQL
				buf.WriteRune(r)
				continue
			}
			if r != ',' {
				return nil, fmt.Errorf("expect comma at %v", i)
			}
			options = append(options, buf.String())
			buf.Reset()
			phase = PhaseKey
		}
	}

	// Last part should in PhaseCommaOrEscapeQuote
	switch phase {
	case PhaseKey:
		if buf.Len() > 0 {
			return nil, fmt.Errorf("missing equal sign before eof")
		} else {
			return nil, fmt.Errorf("missing key")
		}
	case PhaseEqualSign:
		return nil, fmt.Errorf("missing value")
	case PhaseInQuote:
		return nil, fmt.Errorf("missing quote before eof")
	case PhaseCommaOrEscapeQuote:
		// success
	}
	options = append(options, buf.String())
	return options, nil
}

func NewCustomFormat(columns []Column, name, param string) (cf *CustomFormat, err error) {
	options, err := ParseCustomParamString(param)
	if err != nil {
		return nil, util.ErrWrap(err, "invalid parameter string for custom format")
	}

	for _, opt := range options {
		if len(opt) >= PostgresNameDataLength {
			return nil, ErrParamOptionTooLong
		}
	}

	return &CustomFormat{
		Columns: columns,
		Name:    name,
		Options: options,
	}, nil
}

// AvroFormat is an avro format
type AvroFormat struct {
	columns                []Column
	SourceColumnName       string
	SchemaURL              string
	SchemaCaOnGpdb         string
	SchemaKeyOnGpdb        string
	SchemaCertOnGpdb       string
	SchemaMinTlsVersion    string
	BytesToBase64          bool
	IgnoreDeserializeError bool
	SchemaPathOnGpdb       string
}

// GetColumns returns Columns list
func (af *AvroFormat) GetColumns() []Column {
	return af.columns
}

// BinaryFormat is a binary format
type BinaryFormat struct {
	SourceColumnName string
	columns          []Column
}

// GetColumns returns Columns list
func (bf *BinaryFormat) GetColumns() []Column {
	return bf.columns
}

// CSVFormat is a CSV format
type CSVFormat struct {
	Columns           []Column
	Delimiter         string
	Quote             string
	Null              string
	Escape            string
	ForceNotNull      string
	NewLine           string
	FillMissingFields bool
	Header            bool
	FormatJob         string
}

// GetColumns returns Columns list
func (cf *CSVFormat) GetColumns() []Column {
	return cf.Columns
}

func (cf *CSVFormat) Validate() error {
	if cf.NewLine != "" {
		switch cf.NewLine {
		case "CR":
			fallthrough
		case "LF":
			fallthrough
		case "CRLF":
			return nil
		default:
			return errors.New("newline valid options: [CR, LF, CRLF]")
		}
	}
	return nil
}

// DelimitedFormat is a format with a delimiter
type DelimitedFormat struct {
	Columns   []Column
	Delimiter string
	EolPrefix string
	Escape    string
	Quote     string
}

// GetColumns returns Columns list
func (df *DelimitedFormat) GetColumns() []Column {
	return df.Columns
}

// JSONFormat is a JSON format
type JSONFormat struct {
	Column  Column
	columns []Column
	IsJsonl bool
	NewLine string
}

// GetColumns returns Columns list
func (jf *JSONFormat) GetColumns() []Column {
	return jf.columns
}

// ProtobufFormat is a Protobuf format
type ProtobufFormat struct {
	Columns []Column
}

// GetColumns returns Columns list
func (pbf *ProtobufFormat) GetColumns() []Column {
	return pbf.Columns
}

type CustomFormat struct {
	Columns []Column

	Name    string
	Options []string
}

// GetColumns returns Columns list
func (cf *CustomFormat) GetColumns() []Column {
	return cf.Columns
}

// SourceDataFormatter is one of the valid formats.
// Each implementation of SourceDataFormatter will have its own sets of
// extra options, used by corresponding Format in server/format package.
type SourceDataFormatter interface {
	GetColumns() []Column // Used by exec engine to create external table
}

// Column describes a db column
type Column struct {
	Name string `yaml:"NAME"`
	Type string `yaml:"TYPE"`
}

func newSingleColumns(name string, typ string) []Column {
	if "" == name {
		return nil
	}
	return []Column{{Name: name, Type: typ}}
}

// ConfigInputOption describes various options of input data
type ConfigInputOption struct {
	Columns []Column `yaml:"COLUMNS" default:"EMPTY"`
	//Format is only used for V1
	Format      string `yaml:"FORMAT"`
	JSONLOption struct {
		NewLine string `yaml:"NEWLINE" default:"\n"`
	} `yaml:"JSONL_OPTION" default:"EMPTY"`
	DelimitedOption struct {
		Delimiter string `yaml:"DELIMITER"`
		EolPrefix string `yaml:"EOL_PREFIX"`
		Quote     string `yaml:"QUOTE"`
		Escape    string `yaml:"ESCAPE"`
	} `yaml:"DELIMITED_OPTION" default:"EMPTY"`
	CSVOption struct {
		Delimiter         string `yaml:"DELIMITER" default:","`
		Quote             string `yaml:"QUOTE" default:"EMPTY"`
		Null              string `yaml:"NULL_STRING" default:"EMPTY_STRING"`
		Escape            string `yaml:"ESCAPE" default:"EMPTY"`
		ForceNotNull      string `yaml:"FORCE_NOT_NULL" default:"EMPTY"`
		NewLine           string `yaml:"NEWLINE" default:"EMPTY"`
		FillMissingFields bool   `yaml:"FILL_MISSING_FIELDS"`
		Header            bool   `yaml:"HEADER"`
		FormatJob         string
	} `yaml:"CSV_OPTION" default:"EMPTY"`
	AvroOption struct {
		SchemaURL              string `yaml:"SCHEMA_REGISTRY_ADDR"`
		BytesToBase64          bool   `yaml:"BYTES_TO_BASE64"`
		IgnoreDeserializeError bool   `yaml:"IGNORE_DESERIALIZE_ERROR"`
		SchemaPathOnGpdb       string `yaml:"SCHEMA_PATH_ON_GPDB"`
		SchemaCaOnGpdb         string `yaml:"SCHEMA_CA_ON_GPDB"`
		SchemaCertOnGpdb       string `yaml:"SCHEMA_CERT_ON_GPDB"`
		SchemaKeyOnGpdb        string `yaml:"SCHEMA_KEY_ON_GPDB"`
		SchemaMinTlsVersion    string `yaml:"SCHEMA_MIN_TLS_VERSION"`
	} `yaml:"AVRO_OPTION" default:"EMPTY"`
	CustomOption struct {
		Name     string `yaml:"NAME"`
		ParamStr string `yaml:"PARAMSTR"`
	} `yaml:"CUSTOM_OPTION" default:"EMPTY"`
}

// NewSourceDataFormatterFromConfigInputOption converts ConfigInputOption to one of SourceDataFormatter
// ConfigInputOption is the same layout of yaml config. Options of every type of format exists at the
// same level. By converting to a SourceDataFormatter we eliminate this complexity.
func NewSourceDataFormatterFromConfigInputOption(option *ConfigInputOption) (format SourceDataFormatter, err error) {
	if option == nil {
		return
	}
	// If no column name in ConfigInputOption, provide a default for single column types.
	// Currently AVRO, BINARY and JSON are single column types.
	firstColumnName := ""
	firstColumnType := ""
	if len(option.Columns) > 0 {
		// Use the first column if provided in ConfigInputOption
		firstColumnName = option.Columns[0].Name
		firstColumnType = option.Columns[0].Type
	}
	switch option.Format {
	case "DELIMITED":
		format, err = NewDelimitedFormat(option.Columns, option.DelimitedOption.Delimiter, option.DelimitedOption.EolPrefix, option.DelimitedOption.Quote, option.DelimitedOption.Escape)
	case "CSV":
		format, err = NewCSVFormat(option.Columns, &CSVFormatOpts{
			Delimiter:         option.CSVOption.Delimiter,
			Quote:             option.CSVOption.Quote,
			Null:              option.CSVOption.Null,
			Escape:            option.CSVOption.Escape,
			ForceNotNull:      option.CSVOption.ForceNotNull,
			NewLine:           option.CSVOption.NewLine,
			FillMissingFields: option.CSVOption.FillMissingFields,
			Header:            option.CSVOption.Header,
			FormatJob:         option.CSVOption.FormatJob,
		})
	case "AVRO":
		format, err = NewAvroFormat(&AvroFormatOpts{
			SourceColumnName:       firstColumnName,
			SchemaURL:              option.AvroOption.SchemaURL,
			SchemaPathOnGpdb:       option.AvroOption.SchemaPathOnGpdb,
			SchemaCaOnGpdb:         option.AvroOption.SchemaCaOnGpdb,
			SchemaCertOnGpdb:       option.AvroOption.SchemaCertOnGpdb,
			SchemaKeyOnGpdb:        option.AvroOption.SchemaKeyOnGpdb,
			SchemaMinTlsVersion:    option.AvroOption.SchemaMinTlsVersion,
			BytesToBase64:          option.AvroOption.BytesToBase64,
			IgnoreDeserializeError: option.AvroOption.IgnoreDeserializeError})
	case "JSON":
		format, err = NewJSONFormat(firstColumnName, firstColumnType, false, "")
	case "JSONL":
		newLine := option.JSONLOption.NewLine
		if newLine == "" {
			newLine = "\n"
		}
		format, err = NewJSONFormat(firstColumnName, firstColumnType, true, newLine)
	case "BINARY":
		format, err = NewBinaryFormat(firstColumnName)
	case "PROTOBUF":
		format, err = NewProtobufFormat(option.Columns)
	case "CUSTOM":
		format, err = NewCustomFormat(option.Columns, option.CustomOption.Name, option.CustomOption.ParamStr)
	default:
		err = errors.Errorf("%s formatter is not supported!", option.Format)
	}
	if err == nil {
		columns := format.GetColumns()
		// Both column name and type are required, check if any missing
		for _, col := range columns {
			if col.Name == "" {
				err = errors.Errorf("NAME is missing for Input.Columns")
				break
			}
			if col.Type == "" {
				err = errors.Errorf("TYPE is missing for Input.Columns %s", col.Name)
				break
			}
		}
	}
	return
}

// NewErrorLimit create ErrorLimit from string
func NewErrorLimit(errorLimit string) (ErrorLimit, error) {
	if errorLimit == "1" {
		return "", ErrLimitInvalid
	}

	if errorLimit == "" {
		errorLimit = defaultErrorLimitString

	}

	return ErrorLimit(errorLimit), nil
}

// ErrorLimit is used in engine to create external table
type ErrorLimit string

func (el ErrorLimit) String() string {
	return string(el)
}

// Get parses the error limit string into count or percent.
func (el ErrorLimit) Get() (errCount int64, errPercent int, err error) {
	errorLimit := el.String()
	if errorLimit == "" {
		// No error limit, return zero.
		return
	}
	if strings.HasSuffix(errorLimit, "%") {
		errCount = 0
		errPercent, err = strconv.Atoi(strings.TrimSuffix(errorLimit, "%"))
		if err != nil {
			return 0, 0, ErrLimitInvalid
		}
		if errPercent <= 0 || errPercent >= 100 {
			return 0, 0, ErrLimitInvalid
		}
	} else {
		errPercent = 0
		errCount, err = strconv.ParseInt(errorLimit, 10, 64)
		// ERROR LIMIT 1 is not alloed in GPDB.
		if err != nil {
			return 0, 0, ErrLimitInvalid
		}
		if errCount < 0 {
			return 0, 0, ErrLimitInvalid
		}
	}
	return
}

// ColumnMap represents an entry of column mapping
type ColumnMap struct {
	Name       string `yaml:"NAME"`
	Expression string `yaml:"EXPRESSION"`
}

// NewBatchColumnMap return ColumnMap by mapping
func NewBatchColumnMap(maps map[string]string) (mapping []ColumnMap) {
	length := len(maps)
	if 0 == length {
		return nil
	}
	mapping = make([]ColumnMap, length)
	var i int
	for name, expression := range maps {
		mapping[i].Name = name
		mapping[i].Expression = expression
		i++
	}
	return mapping
}

// ConfigInput describes input information of a job
type ConfigInput struct {
	Filter     string
	Encoding   string
	ErrorLimit ErrorLimit
}

// ConfigOutput describes output information of a job
type ConfigOutput struct {
	Table           string                `yaml:"TABLE"`
	Schema          string                `yaml:"SCHEMA" default:"public"`
	Mode            string                `yaml:"MODE" default:"insert"`
	MatchColumns    []string              `yaml:"MATCH_COLUMNS" default:"EMPTY"`
	UpdateColumns   []string              `yaml:"UPDATE_COLUMNS" default:"EMPTY"`
	OrderColumns    []string              `yaml:"ORDER_COLUMNS" default:"NULL"`
	UpdateCondition string                `yaml:"UPDATE_CONDITION" default:"NULL"`
	DeleteCondition string                `yaml:"DELETE_CONDITION" default:"NULL"`
	Mapping         []ColumnMap           `yaml:"MAPPING" default:"EMPTY"`
	Transformer     *ConfigUDFTransformer `yaml:"TRANSFORMER"`
	Filter          string                `yaml:"FILTER" default:"NULL"`
}

// ConfigMetadata describes job metadata
type ConfigMetadata struct {
	Schema string `yaml:"SCHEMA" default:"$Output.Schema"`
}

// NewConfigMetadata returns a ConfigMetadata object
// use default "public" if empty
func NewConfigMetadata(sche string) ConfigMetadata {
	if "" == sche {
		sche = DefaultSchemaName
	}
	return ConfigMetadata{
		Schema: sche,
	}
}

// ConfigSchedule describes job schedule
type ConfigSchedule struct {
	RetryInterval           string `yaml:"RETRY_INTERVAL" default:"5m"`
	MaxRetries              int    `yaml:"MAX_RETRIES"`
	RunningDuration         string `yaml:"RUNNING_DURATION" default:"-1s"`
	AutoStopRestartInterval string `yaml:"AUTO_STOP_RESTART_INTERVAL" default:"-1s"`
	interval                time.Duration
	runningDuration         time.Duration
	autoStopRestartInterval time.Duration
	MaxRestartTimes         int    `yaml:"MAX_RESTART_TIMES" default:"0"`
	QuitAtEOFAfter          string `yaml:"QUIT_AT_EOF_AFTER" default:"NULL"`
}

// ConfigAlert describes alert action when job status changes
type ConfigAlert struct {
	Command string `yaml:"COMMAND" default:"NULL"`
	Timeout string `yaml:"TIMEOUT" default:"-1s"`
	timeout time.Duration
	Workdir string `yaml:"WORKDIR" default:"NULL"`
}

// ConfigTransformer describes transformer config
type ConfigTransformer struct {
	Path       string            `yaml:"PATH" default:""`
	OnInit     string            `yaml:"ON_INIT" default:""`
	Transform  string            `yaml:"TRANSFORM" default:"Transform"`
	Properties map[string]string `yaml:"PROPERTIES" default:"NULL"`
}

// ConfigUDFTransformer describes udf based transformer config
type ConfigUDFTransformer struct {
	Transform  string            `yaml:"TRANSFORM"`
	Properties map[string]string `yaml:"PROPERTIES" default:"NULL"`
	Columns    []string          `yaml:"COLUMNS" default:"EMPTY"`
}

var (
	// ErrInvalidRetryInterval is returned when ConfigSchedule.Validate
	ErrInvalidRetryInterval = errors.Errorf("Invalid value for RETRY_INTERVAL")
	// ErrInvalidMaxRetry is returned when ConfigSchedule.Validate
	ErrInvalidMaxRetry = errors.Errorf("Invalid value for MAX_RETRIES")
	// ErrInvalidRunningDuration is returned when ConfigSchedule.Validate
	ErrInvalidRunningDuration = errors.Errorf("Invalid value for RUNNING_DURATION")
	// ErrInvalidAutoStopRestartInterval is returned when ConfigSchedule.Validate
	ErrInvalidAutoStopRestartInterval = errors.Errorf("Invalid value for AUTO_STOP_RESTART_INTERVAL")
	// ErrInvalidMaxRestartTimes is returned when ConfigSchedule.Validate
	ErrInvalidMaxRestartTimes = errors.Errorf("Invalid value for MAX_RESTART_TIMES")
	// ErrInvalidQuitAtEOFAfter is returned when ConfigSchedule.Validate
	ErrInvalidQuitAtEOFAfter = errors.Errorf("Invalid value for QUIT_AT_EOF_AFTER")
	// ErrInvalidCommand is returned when ConfigAlert.Validate
	ErrInvalidCommand = errors.Errorf("Invalid value for COMMAND")
	// ErrInvalidTimeout is returned when ConfigAlert.Validate
	ErrInvalidTimeout = errors.Errorf("Invalid value for TIMEOUT")
	// ErrInvalidWorkdir is returned when ConfigAlert.Validate
	ErrInvalidWorkdir = errors.Errorf("Invalid value for WORKDIR")
)

// GetTargetTable returns output schema.table name
func (output *ConfigOutput) GetTargetTable() string {
	return db.GetQuotedSchemaTable(output.Schema, output.Table)
}

// Validate validates ConfigOutput
func (output *ConfigOutput) Validate() (err error) {
	switch output.Mode {
	case ModeInsert:
	case ModeUpdate:
		fallthrough
	case ModeMerge:
		if len(output.MatchColumns) == 0 {
			err = ErrMissingMatchColumns
		}
	default:
		err = ErrUnknownMode
	}
	return
}

// Validate validates ConfigSchedule
func (cs *ConfigSchedule) Validate() error {
	if cs.MaxRetries < -1 {
		return ErrInvalidMaxRetry
	}

	if 0 == cs.MaxRetries {
		cs.RetryInterval = ""
		cs.interval = time.Duration(0)
	} else {
		d := util.NewDuration(cs.RetryInterval)
		if err := d.ValidateAndParse(); err != nil {
			return util.ErrWrap(err, ErrInvalidRetryInterval.Error())
		}
		cs.interval = d.GetDurationTime()
	}

	if cs.RunningDuration == "-1s" || cs.RunningDuration == "" {
		cs.RunningDuration = ""
		cs.runningDuration = time.Duration(0)
	} else {
		d := util.NewDuration(cs.RunningDuration)
		if err := d.ValidateAndParse(); err != nil {
			return util.ErrWrap(err, ErrInvalidRunningDuration.Error())
		}
		cs.runningDuration = d.GetDurationTime()
	}

	if cs.MaxRestartTimes <= -1 {
		return ErrInvalidMaxRestartTimes
	}

	if cs.AutoStopRestartInterval == "-1s" || cs.AutoStopRestartInterval == "" {
		cs.AutoStopRestartInterval = ""
		cs.autoStopRestartInterval = time.Duration(0)
	} else {
		d := util.NewDuration(cs.AutoStopRestartInterval)
		if err := d.ValidateAndParse(); err != nil {
			return util.ErrWrap(err, ErrInvalidAutoStopRestartInterval.Error())
		}
		cs.autoStopRestartInterval = d.GetDurationTime()
	}

	if cs.QuitAtEOFAfter == "NULL" || cs.QuitAtEOFAfter == "" {
		cs.QuitAtEOFAfter = ""
	} else if !checkTimeFormat(cs.QuitAtEOFAfter) {
		return ErrInvalidQuitAtEOFAfter
	}
	return nil
}

// Validate validates ConfigAlert
func (ca *ConfigAlert) Validate() error {
	if ca.Command == "NULL" || ca.Command == "" {
		ca.Command = ""
	}
	if ca.Workdir == "NULL" || ca.Workdir == "" {
		ca.Workdir = ""
	}
	if ca.Timeout == "-1s" || ca.Timeout == "" {
		ca.Timeout = ""
		ca.timeout = time.Duration(0 * time.Second)
	} else {
		d := util.NewDuration(ca.Timeout)
		if err := d.ValidateAndParse(); err != nil {
			return util.ErrWrap(err, ErrInvalidTimeout.Error())
		}
		ca.timeout = d.GetDurationTime()
	}
	return nil
}

// time format like 12:00:00 will return true
func checkTimeFormat(t string) bool {
	re := regexp.MustCompile(`^([0-9]|0[0-9]|1[0-9]|2[0-3]):([0-9]|[0-5][0-9]):([0-9]|[0-5][0-9])$`)
	return re.MatchString(t)
}

// GetRetryInterval returns the interval as time.Duration, must call Validate first.
func (cs *ConfigSchedule) GetRetryInterval() time.Duration {
	return cs.interval
}

// GetRunningDuration returns the interval as time.Duration, must call Validate first.
func (cs *ConfigSchedule) GetRunningDuration() time.Duration {
	return cs.runningDuration
}

// GetAutoStopRestartInterval returns the interval as time.Duration, must call Validate first.
func (cs *ConfigSchedule) GetAutoStopRestartInterval() time.Duration {
	return cs.autoStopRestartInterval
}

// GetMaxRestartTimes returns the MaxRestartTimes as int, must call Validate first.
func (cs *ConfigSchedule) GetMaxRestartTimes() int {
	return cs.MaxRestartTimes
}

// GetQuitAtEOFAfter returns the QuitAtEOFAfter as string, must call Validate first.
func (cs *ConfigSchedule) GetQuitAtEOFAfter() string {
	return cs.QuitAtEOFAfter
}

// GetAlertCommand returns the Command as string, must call Validate first.
func (ca *ConfigAlert) GetAlertCommand() string {
	return ca.Command
}

// GetAlertTimeout returns the Timeout as string, must call Validate first.
func (ca *ConfigAlert) GetAlertTimeout() time.Duration {
	return ca.timeout
}

// GetAlertWorkdir returns the Workdir as string, must call Validate first.
func (ca *ConfigAlert) GetAlertWorkdir() string {
	return ca.Workdir
}

// ValidateNode checks for missing value and fills default value
func ValidateNode(v reflect.Value, t reflect.StructField) error {
	if t.Tag == "" && v.Kind() != reflect.Struct {
		return nil
	}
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
	case reflect.Ptr:
		err := ValidateNode(v.Elem(), t)
		if err != nil {
			return err
		}
		return nil
	case reflect.Slice:
		if def == "" && v.Len() == 0 {
			return errors.Errorf("missing %s", t.Name)
		}
	case reflect.String:
		if def == "" {
			_, OK := MissItemAcceptableList[t.Name]
			if !OK && v.Len() == 0 {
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
	case reflect.Bool:
		// golang will set bool default to false if it is not sepcified in config
		// when bool is false, we cannot know if it's set by default or by user config
		// but we still need this case to validate bool, otherwise bool type will report an err
	default:
		if def != "" {
			return errors.Errorf("Unsupported type %s", v.Type())
		}
	}
	return nil
}

// ConfigCommonContainer contains common configs of all job types
type ConfigCommonContainer interface {
	GetInput() *ConfigInput
	GetOutput() *ConfigOutput
	GetOutputs() []*ConfigOutput
	GetMetadata() *ConfigMetadata
	GetSchedule() *ConfigSchedule
	GetAlert() *ConfigAlert
	GetConfigKeyByID(id int) string
}

// Meta is metadata for each data
type Meta ConfigInputOption

// Verify checks the fields in Meta if is valid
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
	option := (*ConfigInputOption)(m)
	if !strings.EqualFold(option.Format, FormatJSON) {
		err = ErrFormatInMetaInvalid
	}

	option.Format = FormatJSON
	return
}

// verify Meta.Columns
func (m *Meta) verifyColumns() (err error) {
	option := (*ConfigInputOption)(m)
	if 1 != len(option.Columns) {
		err = ErrColumnNumberInMetaInvalid
		return
	}
	typ := &option.Columns[0].Type
	if !strings.EqualFold(*typ, TypeJSON) && !strings.EqualFold(*typ, TypeJSONB) {
		err = ErrColumnTypeInMetaInvalid
		return
	}
	*typ = strings.ToUpper(*typ)
	return
}

type ConfigVersion struct {
	Version *string `yaml:"VERSION" default:"1"`
}

type HistoryTableProvider interface {
	GetHistoryTable() string
	GetHistoryTableKey() string
	GetDeprecatedHistoryTable() string
	GetHistoryTables() map[string]string
}
