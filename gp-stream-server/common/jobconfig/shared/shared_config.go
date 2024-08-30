package shared

import (
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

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

// default poll size and timeout
const (
	DefaultPollBatchSizeSeed = 200
	DefaultPollTimeoutMsSeed = 200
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

	ErrMissingTableOrQuery    = errors.New("missing table or query in gpdb source")
	ErrCustomOutputMissingSQL = errors.New("missing sql in OUTPUT.CUSTOM")
)

var MissItemAcceptableList = map[string]struct{}{
	"ErrorLimit":     {},
	"Encoding":       {},
	"Partitions":     {},
	"Consistency":    {},
	"FallbackOffset": {},
	"Table":          {},
	"Queue":          {},
	"Stream":         {},
	"SuperStream":    {},
	"Command":        {},
	"Workdir":        {},
	"OnInit":         {},
}

type Serializable interface {
	Serialize() (string, error)
}

// GreenplumConnection represents gpdb connection information
type GreenplumConnection struct {
	Database string `yaml:"DATABASE"`
	User     string `yaml:"USER"`
	Password string `yaml:"PASSWORD"`
	Host     string `yaml:"HOST"`
	Port     int    `yaml:"PORT"`
}

const (
	// KeywordShadow is keyword to decrypt
	KeywordShadow = "SHADOW:"
)

func IsPasswordShadowed(password string) bool {
	return strings.HasPrefix(password, KeywordShadow)
}

func GetPassword(password string) (pwd string) {
	if IsPasswordShadowed(password) {
		pwd = strings.TrimPrefix(password, KeywordShadow)
	} else {
		pwd = password
	}
	return
}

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

// PostgresNameDataLength is the maximum length of an identifier in postgres and gpdb.
// This limits the option length of custom formatter.
const PostgresNameDataLength = 64

const (
	PhaseKey                = 0
	PhaseEqualSign          = 1
	PhaseInQuote            = 2
	PhaseCommaOrEscapeQuote = 3
)

// Column describes a db column
type Column struct {
	Name  string `yaml:"NAME,omitempty"`
	Type  string `yaml:"TYPE,omitempty"`
	Alias string `yaml:"ALIAS,omitempty"`
}

func IgnoredColumnCount(columns []Column) int {
	count := 0
	for _, column := range columns {
		if column.Type == KeywordIgnored {
			count++
		}
	}
	return count
}

// FormatColumnsToString constructs the element list in engine SQL query.
// For insert executor, INSERT INTO table (ELEMENT LIST).
func FormatColumnsToString(inputColumns []Column) string {
	count := len(inputColumns)
	// input Columns for data API only have name, and it is used for
	// getting target columns in ext engine
	// Ext columns for data API always use 'like target table'
	if count == 0 || IgnoredColumnCount(inputColumns) == count {
		// no columns or all columns are ignored
		return ""
	}
	ignored := 0
	columns := make([]string, count)
	for i, c := range inputColumns {
		// serial will create additional tables,
		// replace with int instead.
		t := strings.ToLower(c.Type)
		if t == "serial" {
			t = "int"
		} else if t == "bigserial" {
			t = "bigint"
		}
		if c.Name == KeywordIgnored {
			ignored++
			columns[i] = fmt.Sprintf("%s%v %s", KeywordIgnored, ignored, t)
		} else {
			columns[i] = c.Name + " " + t
		}
	}
	return strings.Join(columns, ", ")
}

// ConfigInputOption describes various options of input data
type ConfigInputOption struct {
	Columns []Column `yaml:"COLUMNS,omitempty" default:"EMPTY"`
	//Format is only used for V1
	Format      string `yaml:"FORMAT,omitempty"`
	JSONLOption struct {
		NewLine string `yaml:"NEWLINE,omitempty" default:"\n"`
	} `yaml:"JSONL_OPTION,omitempty" default:"EMPTY"`
	DelimitedOption struct {
		Delimiter string `yaml:"DELIMITER,omitempty"`
		EolPrefix string `yaml:"EOL_PREFIX,omitempty"`
		Quote     string `yaml:"QUOTE,omitempty"`
		Escape    string `yaml:"ESCAPE,omitempty"`
	} `yaml:"DELIMITED_OPTION,omitempty" default:"EMPTY"`
	CSVOption struct {
		Delimiter         string `yaml:"DELIMITER,omitempty" default:","`
		Quote             string `yaml:"QUOTE,omitempty" default:"EMPTY"`
		Null              string `yaml:"NULL_STRING,omitempty" default:"EMPTY_STRING"`
		Escape            string `yaml:"ESCAPE,omitempty" default:"EMPTY"`
		ForceNotNull      string `yaml:"FORCE_NOT_NULL,omitempty" default:"EMPTY"`
		NewLine           string `yaml:"NEWLINE,omitempty" default:"EMPTY"`
		FillMissingFields bool   `yaml:"FILL_MISSING_FIELDS,omitempty"`
		Header            bool   `yaml:"HEADER,omitempty"`
		FormatJob         string
	} `yaml:"CSV_OPTION,omitempty" default:"EMPTY"`
	AvroOption struct {
		SchemaURL              string `yaml:"SCHEMA_REGISTRY_ADDR,omitempty"`
		BytesToBase64          bool   `yaml:"BYTES_TO_BASE64,omitempty"`
		IgnoreDeserializeError bool   `yaml:"IGNORE_DESERIALIZE_ERROR,omitempty"`
		SchemaPathOnGpdb       string `yaml:"SCHEMA_PATH_ON_GPDB,omitempty"`
		SchemaCaOnGpdb         string `yaml:"SCHEMA_CA_ON_GPDB,omitempty"`
		SchemaCertOnGpdb       string `yaml:"SCHEMA_CERT_ON_GPDB,omitempty"`
		SchemaKeyOnGpdb        string `yaml:"SCHEMA_KEY_ON_GPDB,omitempty"`
		SchemaMinTlsVersion    string `yaml:"SCHEMA_MIN_TLS_VERSION,omitempty"`
		ShadowPasswd           bool   `yaml:"SHADOW_PASSWD,omitempty"`
	} `yaml:"AVRO_OPTION,omitempty" default:"EMPTY"`
	CustomOption struct {
		Name     string `yaml:"NAME,omitempty"`
		ParamStr string `yaml:"PARAMSTR,omitempty"`
	} `yaml:"CUSTOM_OPTION,omitempty" default:"EMPTY"`
}

type ConfigHeaderInputOption struct {
	ConfigInputOption `yaml:",inline"`
	BinaryHeaders     []string `yaml:"BINARY_HEADERS,omitempty" default:"EMPTY"`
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

// ColumnMappings represents a slice of ColumnMap
type ColumnMappings []ColumnMap

// UnmarshalYAML is a method defined in yaml.Unmarshaler, we implement this interface to custom decode for yaml
// We customize this func, so we can process the 3 following MAPPING style:
//
// style1:
//
//	`
//	 MAPPING:
//	 - NAME: id1
//	 - EXPRESSION: c1
//	 - NAME: id2
//	 - EXPRESSION: c2
//	 `
//
// style2:
//
//	`
//	 MAPPING:
//	  id1: c1
//	  id2: c2
//		`
//
// style3:
//
//	`
//	 MAPPING:
//	  - id1: c1
//	  - id2: c2
func (c *ColumnMappings) UnmarshalYAML(unmarshal func(interface{}) error) error {
	var (
		style1 = make([]ColumnMap, 0)
		style2 = make(map[string]string, 0)
		style3 = make([]map[string]string, 0)
		err    error
	)
	// try to decode with style 1
	if err = unmarshal(&style1); err == nil {
		*c = style1
		return nil
	}

	// try to decode with style 2
	if err = unmarshal(&style2); err == nil {
		for name, expression := range style2 {
			*c = append(*c, ColumnMap{Name: strings.Trim(name, `"'`), Expression: expression})
		}
		return nil
	}

	// try to decode with style 3
	if err = unmarshal(&style3); err == nil {
		for _, v := range style3 {
			for name, expression := range v {
				*c = append(*c, ColumnMap{Name: strings.Trim(name, `"'`), Expression: expression})
			}
		}
		return nil
	}
	return err
}

// ConfigForeignInput describes input information of a job
type ConfigForeignInput struct {
	Filter     string
	Encoding   string
	ErrorLimit ErrorLimit
}

// ConfigGreenplumInput describes input information of a foreign target job
type ConfigGreenplumInput struct {
	Table  string `yaml:"TABLE"`
	Schema string `yaml:"SCHEMA" default:"public"`
	// implement "order by" later, if needed...
	//"order by" is not so easy
	// if rows are ordered per segment, then we can perform a merge sort in memory; otherwise we must perform a merge sort on disk
	// OrderColumns []string              `yaml:"ORDER_COLUMNS" default:"NULL"`
	Mapping     ColumnMappings        `yaml:"MAPPING" default:"EMPTY"`
	Transformer *ConfigUDFTransformer `yaml:"TRANSFORMER"`
	Filter      string                `yaml:"FILTER" default:"NULL"`

	Query string `yaml:"QUERY" default:"NULL"`
}

// ConfigGreenplumOutput describes output information of a foreign source job
type ConfigGreenplumOutput struct {
	Table           string                `yaml:"TABLE,omitempty"`
	Schema          string                `yaml:"SCHEMA,omitempty" default:"public"`
	Mode            string                `yaml:"MODE,omitempty" default:"insert"`
	MatchColumns    []string              `yaml:"MATCH_COLUMNS,omitempty" default:"EMPTY"`
	UpdateColumns   []string              `yaml:"UPDATE_COLUMNS,omitempty" default:"EMPTY"`
	OrderColumns    []string              `yaml:"ORDER_COLUMNS,omitempty" default:"NULL"`
	UpdateCondition string                `yaml:"UPDATE_CONDITION,omitempty" default:"NULL"`
	DeleteCondition string                `yaml:"DELETE_CONDITION,omitempty" default:"NULL"`
	Mapping         ColumnMappings        `yaml:"MAPPING,omitempty" default:"EMPTY"`
	Transformer     *ConfigUDFTransformer `yaml:"TRANSFORMER,omitempty"`
	Custom          *ConfigCustom         `yaml:"CUSTOM,omitempty"`
	Filter          string                `yaml:"FILTER,omitempty" default:"NULL"`
}

// ConfigMetadata describes job metadata
type ConfigMetadata struct {
	Schema string `yaml:"SCHEMA,omitempty" default:"$Output.Schema"`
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
	RetryInterval           string `yaml:"RETRY_INTERVAL,omitempty" default:"5m"`
	MaxRetries              int    `yaml:"MAX_RETRIES,omitempty"`
	RunningDuration         string `yaml:"RUNNING_DURATION,omitempty" default:"-1s"`
	AutoStopRestartInterval string `yaml:"AUTO_STOP_RESTART_INTERVAL,omitempty" default:"-1s"`
	interval                time.Duration
	runningDuration         time.Duration
	autoStopRestartInterval time.Duration
	MaxRestartTimes         int    `yaml:"MAX_RESTART_TIMES,omitempty" default:"0"`
	QuitAtEOFAfter          string `yaml:"QUIT_AT_EOF_AFTER,omitempty" default:"NULL"`
}

// ConfigAlert describes alert action when job status changes
type ConfigAlert struct {
	Command string `yaml:"COMMAND" default:"NULL"`
	Timeout string `yaml:"TIMEOUT" default:"-1s"`
	timeout time.Duration
	Workdir string `yaml:"WORKDIR" default:"NULL"`
}

// ConfigPoll replace yaml parsing
type ConfigPoll struct {
	Timeout   int64 `yaml:"TIMEOUT,omitempty" default:"200"`
	BatchSize int   `yaml:"BATCHSIZE,omitempty" default:"200"`
}

// Reset resets maxCount and intervalMs
// BatchSize = min(BatchSize, maxRow)
// Timeout = min(Timeout, interval)
func (cp *ConfigPoll) Reset(maxCount int64, intervalMs int64) {
	cp.SetBatchSize(int(maxCount))
	cp.SetTimeout(intervalMs)
}

func (cp *ConfigPoll) SetBatchSize(maxCount int) {
	if 0 < maxCount && maxCount < cp.BatchSize {
		cp.BatchSize = maxCount
	}
}

func (cp *ConfigPoll) SetTimeout(intervalMs int64) {
	if 0 < intervalMs && intervalMs < cp.Timeout {
		cp.Timeout = intervalMs
	}
}

type ConfigCommit struct {
	IdleDuration        int    `yaml:"IDLE_DURATION"`
	MaxRow              int64  `yaml:"MAX_ROW"`
	Interval            int64  `yaml:"MINIMAL_INTERVAL"`
	SaveFailingBatch    bool   `yaml:"SAVE_FAILING_BATCH"`
	RecoverFailingBatch bool   `yaml:"RECOVER_FAILING_BATCH"`
	Consistency         string `yaml:"CONSISTENCY"`
}

type ConfigTask struct {
	BatchSQL      string `yaml:"POST_BATCH_SQL" default:"NULL"`
	BatchInterval uint64 `yaml:"BATCH_INTERVAL"`
	PrepareSQL    string `yaml:"PREPARE_SQL" default:"NULL"`
	TeardownSQL   string `yaml:"TEARDOWN_SQL" default:"NULL"`
}

// ConfigTransformer describes transformer config
type ConfigTransformer struct {
	Path       string            `yaml:"PATH,omitempty" default:""`
	OnInit     string            `yaml:"ON_INIT,omitempty" default:""`
	Transform  string            `yaml:"TRANSFORM,omitempty" default:"Transform"`
	Properties map[string]string `yaml:"PROPERTIES,omitempty" default:"NULL"`
}

// ConfigUDFTransformer describes udf based transformer config
type ConfigUDFTransformer struct {
	Transform  string            `yaml:"TRANSFORM"`
	Properties map[string]string `yaml:"PROPERTIES" default:"NULL"`
	Columns    []string          `yaml:"COLUMNS" default:"EMPTY"`
}

type ConfigCustom struct {
	SQL     string   `yaml:"SQL"`
	Columns []string `yaml:"COLUMNS" default:"EMPTY"`
}

func (custom *ConfigCustom) Validate() error {
	if len(custom.SQL) == 0 {
		return ErrCustomOutputMissingSQL
	}
	return nil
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

// Validate validates ConfigGreenplumOutput
func (input *ConfigGreenplumInput) Validate() error {
	if input.Table == "" && input.Query == "" {
		return ErrMissingTableOrQuery
	}
	return nil
}

func (input *ConfigGreenplumInput) IsCustomQuery() bool {
	return input.Query != ""
}

// Validate validates ConfigGreenplumOutput
func (output *ConfigGreenplumOutput) Validate() (err error) {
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

	if output.Custom != nil {
		if err = output.Custom.Validate(); err != nil {
			return
		}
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

	if cs.MaxRestartTimes < -1 {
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
	GetForeignInput() *ConfigForeignInput
	GetGreenplumOutput() *ConfigGreenplumOutput
	GetGreenplumOutputs() []*ConfigGreenplumOutput
	GetGreenplumInputs() []*ConfigGreenplumInput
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
