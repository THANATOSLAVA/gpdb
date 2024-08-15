package kafkaconfig

import (
	"crypto/md5"
	"encoding/hex"
	"sort"
	"strconv"
	"strings"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
	yaml "gopkg.in/yaml.v2"
)

var _ shared.ConfigCommonContainer = (*ForeignSourceJobConfig)(nil)

const (
	HistoryTablePrefix           = "gpkafka"
	DeprecatedHistoryTablePrefix = "deprecate"
	CommonDelimiter              = "_"
	DefaultLocalPort             = 8080
	defaultIntervalMS            = 5000
	DefaultPollBatchSizeSeed     = 200
	DefaultPollTimeoutMsSeed     = 200
)

const (
	DataLocationValue = iota
	DataLocationKey
	DataLocationKeyValue
)

// fallback reset offset
const (
	FallbackEarliest = "earliest"
	FallbackLatest   = "latest"
)

// maxCount or intervalms error
var (
	ErrMaxCountOrIntervalInvalid   = errors.New("batch max count or interval can not be less than 0")
	ErrRecoverNeedFailingBatch     = errors.New("recover requires save failing batch to be enabled")
	ErrPartitionRangeFormatInvalid = errors.New("invalid partition range format")
	ErrPartitionRangeIndexInvalid  = errors.New("invalid partition range index")
	ErrPartitionNumberInvalid      = errors.New("invalid partition number")
	ErrInvalidIdleDuration         = errors.New("invalid idle duration, must be -1, 0, or positive number")
	ErrConsistencyModeInvalid      = errors.New("invalid consistency mode")
	ErrFallbackOffsetInvalid       = errors.New("invalid fallback reset offset option")
)

type ConfigVersion struct {
	Version *string `yaml:"VERSION" default:"1"`
}

// ConfigPoll replace yaml parsing
type ConfigPoll struct {
	Timeout   int64 `yaml:"TIMEOUT,omitempty" default:"200"`
	BatchSize int   `yaml:"BATCHSIZE,omitempty" default:"200"`
}

// BatchSize = min(BatchSize, maxRow)
// Timeout = min(Timeout, interval)
func (cp *ConfigPoll) reset(maxCount int64, intervalMs int64) {
	cp.setBatchSize(int(maxCount))
	cp.setTimeout(intervalMs)
}

func (cp *ConfigPoll) setBatchSize(maxCount int) {
	if 0 < maxCount && maxCount < cp.BatchSize {
		cp.BatchSize = maxCount
	}
}

func (cp *ConfigPoll) setTimeout(intervalMs int64) {
	if 0 < intervalMs && intervalMs < cp.Timeout {
		cp.Timeout = intervalMs
	}
}

type ConfigKafkaCommit struct {
	IdleDuration        int    `yaml:"IDLE_DURATION,omitempty"`
	MaxRow              int64  `yaml:"MAX_ROW,omitempty"`
	Interval            int64  `yaml:"MINIMAL_INTERVAL,omitempty"`
	SaveFailingBatch    bool   `yaml:"SAVE_FAILING_BATCH,omitempty"`
	RecoverFailingBatch bool   `yaml:"RECOVER_FAILING_BATCH,omitempty"`
	Consistency         string `yaml:"CONSISTENCY,omitempty"`
}

type ConfigKafkaSource struct {
	Brokers        string `yaml:"BROKERS,omitempty"`
	Topic          string `yaml:"TOPIC,omitempty"`
	Partitions     string `yaml:"PARTITIONS,omitempty"`
	FallbackOffset string `yaml:"FALLBACK_OFFSET,omitempty"`
	partNums       []int
}

// Validate check kafka source partition is valid or not
func (cks *ConfigKafkaSource) Validate() error {
	switch cks.FallbackOffset {
	case "":
	case FallbackEarliest:
	case FallbackLatest:
	default:
		return ErrFallbackOffsetInvalid
	}

	if cks.Partitions == "" {
		return nil
	}
	partitions := strings.Trim(cks.Partitions, "()")
	if partitions == "" {
		return ErrPartitionRangeFormatInvalid
	}
	parts := strings.Split(partitions, ",")
	cks.partNums = make([]int, 0)
	exists := make(map[int]bool)
	for _, part := range parts {
		index := strings.Split(part, "...")
		len := len(index)
		if len > 2 {
			return ErrPartitionRangeFormatInvalid
		}
		i, err := strconv.Atoi(strings.Trim(index[0], " "))
		if err != nil || i < 0 {
			return ErrPartitionNumberInvalid
		}
		if len == 1 {
			if !exists[i] {
				exists[i] = true
				cks.partNums = append(cks.partNums, i)
			}
		} else { // len == 2
			j, err := strconv.Atoi(strings.Trim(index[1], " "))
			if err != nil || j < 0 {
				return ErrPartitionNumberInvalid
			}
			if i > j {
				return ErrPartitionRangeIndexInvalid
			}
			for ; i <= j; i++ {
				if !exists[i] {
					exists[i] = true
					cks.partNums = append(cks.partNums, i)
				}
			}
		}
	}
	sort.Ints(cks.partNums)
	return nil
}

// GetPartitions returns partitions of kafka source
func (cks *ConfigKafkaSource) GetPartitions() []int {
	return cks.partNums
}

type ConfigTask struct {
	BatchSQL      string `yaml:"POST_BATCH_SQL,omitempty" default:"NULL"`
	BatchInterval uint64 `yaml:"BATCH_INTERVAL,omitempty"`
	PrepareSQL    string `yaml:"PREPARE_SQL,omitempty" default:"NULL"`
	TeardownSQL   string `yaml:"TEARDOWN_SQL,omitempty" default:"NULL"`
}

type ConfigInput struct {
	Key           shared.SourceDataFormatter
	Value         shared.SourceDataFormatter
	Meta          shared.SourceDataFormatter
	Header        shared.SourceDataFormatter
	BinaryHeaders []string
	Transformer   *shared.ConfigTransformer
	Filter        string
	Encoding      string
	ErrorLimit    shared.ErrorLimit
	ReadBuffer    int
}

type ForeignSourceJobConfig struct {
	DBConnection shared.GreenplumConnection
	Source       ConfigKafkaSource
	Input        ConfigInput
	Output       *shared.ConfigGreenplumOutput
	Outputs      []*shared.ConfigGreenplumOutput
	Commit       ConfigKafkaCommit
	Metadata     shared.ConfigMetadata
	Poll         ConfigPoll
	Task         ConfigTask
	Properties   map[string]string
	Schedule     shared.ConfigSchedule
	Alert        shared.ConfigAlert
}

// GetForeignInput gets ConfigInput, part of ConfigContainer
func (c *ForeignSourceJobConfig) GetForeignInput() *shared.ConfigForeignInput {
	return &shared.ConfigForeignInput{
		Filter:     c.Input.Filter,
		Encoding:   c.Input.Encoding,
		ErrorLimit: c.Input.ErrorLimit,
	}
}

// GetErrLimit returns  error limit string
func (c *ForeignSourceJobConfig) GetErrLimit() string {
	return c.Input.ErrorLimit.String()
}

// GetFilter returns filter string
func (c *ForeignSourceJobConfig) GetFilter() string {
	return c.Input.Filter
}

// GetEncoding returns encoding string
func (c *ForeignSourceJobConfig) GetEncoding() string {
	return c.Input.Encoding
}

// GetGreenplumOutput returns output or outputs[0] in config
func (c *ForeignSourceJobConfig) GetGreenplumOutput() *shared.ConfigGreenplumOutput {
	if c.Output != nil {
		return c.Output
	}
	if len(c.Outputs) > 0 {
		return c.Outputs[0]
	}
	return nil
}

// GetGreenplumOutputs returns all outputs in config
func (c *ForeignSourceJobConfig) GetGreenplumOutputs() []*shared.ConfigGreenplumOutput {
	if c.Output != nil && c.Outputs == nil {
		return []*shared.ConfigGreenplumOutput{c.Output}
	}
	return c.Outputs
}

func (c *ForeignSourceJobConfig) GetGreenplumInputs() []*shared.ConfigGreenplumInput {
	panic("unsupported by foreign source kafka job")
}

// GetOutputFilter returns output filter in config
func (c *ForeignSourceJobConfig) GetOutputFilter() string {
	return c.Output.Filter
}

// GetMetadata returns metadata in config
func (c *ForeignSourceJobConfig) GetMetadata() *shared.ConfigMetadata {
	return &c.Metadata
}

// GetSchedule returns schedule in config, which is used for retry
func (c *ForeignSourceJobConfig) GetSchedule() *shared.ConfigSchedule {
	return &c.Schedule
}

// GetAlert returns alert in config, which is used for retry
func (c *ForeignSourceJobConfig) GetAlert() *shared.ConfigAlert {
	return &c.Alert
}

// GetKafkaOutputTable returns output table in config
func (c *ForeignSourceJobConfig) GetKafkaOutputTable() string {
	return c.GetGreenplumOutput().Table
}

// GetKafkaOutputSchema returns output schema in config
func (c *ForeignSourceJobConfig) GetKafkaOutputSchema() string {
	return c.GetGreenplumOutput().Schema
}

// GetKafkaOutputTables returns all target tables in config
func (c *ForeignSourceJobConfig) GetKafkaOutputTables() []string {
	tables := make([]string, 0)
	outputs := c.GetGreenplumOutputs()
	for _, output := range outputs {
		tables = append(tables, output.Table)
	}
	return tables
}

// GetMetaSchema returns work schema
func (c *ForeignSourceJobConfig) GetMetaSchema() string {
	return c.Metadata.Schema
}

// GetConfigKey returns a hash value, which is used as jobID and uniqueKey
func (c *ForeignSourceJobConfig) GetConfigKey() string {
	if c.Output != nil {
		schema := c.GetKafkaOutputSchema()
		table := c.GetKafkaOutputTable()
		return c.v132hash(schema, table)
	}
	// for multiple outputs, the config key includes hash of all outputs
	if c.Outputs != nil {
		hasher := md5.New()
		_, _ = hasher.Write([]byte(c.DBConnection.Database))
		for _, output := range c.Outputs {
			_, _ = hasher.Write([]byte(output.Schema))
			_, _ = hasher.Write([]byte(output.Table))
		}
		_, _ = hasher.Write([]byte(c.Source.Topic))
		result := hasher.Sum(nil)
		return hex.EncodeToString(result)
	}
	return ""
}

// GetConfigKeys returns all config keys of each output.
// It is used for history table hash
func (c *ForeignSourceJobConfig) GetConfigKeys() []string {
	keys := make([]string, 0)
	outputs := c.GetGreenplumOutputs()
	for _, output := range outputs {
		keys = append(keys, c.v132hash(output.Schema, output.Table))
	}
	return keys
}

// GetConfigKeyByID returns the config key by output id
func (c *ForeignSourceJobConfig) GetConfigKeyByID(id int) string {
	outputs := c.GetGreenplumOutputs()
	if id < 0 || id >= len(outputs) {
		return ""
	}
	return c.v132hash(outputs[id].Schema, outputs[id].Table)
}

// JobId and TableKey's hash algorithm
func (c *ForeignSourceJobConfig) v132hash(schema, table string) string {
	hasher := md5.New()
	//default write sequence is dictionary order way with config field names
	_, _ = hasher.Write([]byte(c.DBConnection.Database))
	_, _ = hasher.Write([]byte(schema))
	_, _ = hasher.Write([]byte(table))
	_, _ = hasher.Write([]byte(c.Source.Topic))
	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}

// Notice: This API only could be used in test or internal checking,
// e.g: old conf key generation or jobId's validation
func (c *ForeignSourceJobConfig) v130Hash(schema, table string) string {
	hasher := md5.New()
	//default write sequence is dictionary order way with config field names
	_, _ = hasher.Write([]byte(c.DBConnection.Database))
	_, _ = hasher.Write([]byte(schema))
	_, _ = hasher.Write([]byte(table))
	_, _ = hasher.Write([]byte(c.Source.Topic))
	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}

// Notice: This API only could be used in test or internal checking,
// e.g: old conf key generation or jobId's validation
func (c *ForeignSourceJobConfig) v126Hash(schema, table string) string {
	hasher := md5.New()
	_, _ = hasher.Write([]byte(schema))
	_, _ = hasher.Write([]byte(table))
	_, _ = hasher.Write([]byte(c.Source.Topic))
	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}

type HistoryTableProvider interface {
	GetHistoryTable() string
	GetHistoryTableKey() string
	GetDeprecatedHistoryTable() string
	GetHistoryTables() map[string]string
}

type V126HistoryTableProvider ForeignSourceJobConfig
type V130HistoryTableProvider ForeignSourceJobConfig
type V132HistoryTableProvider ForeignSourceJobConfig

// This API is V1.3.1's default provider
func (c *ForeignSourceJobConfig) NewV126HistoryTableProvider() HistoryTableProvider {
	return (*V126HistoryTableProvider)(c)
}

func (c *ForeignSourceJobConfig) NewV130HistoryTableProvider() HistoryTableProvider {
	return (*V130HistoryTableProvider)(c)
}

func (c *ForeignSourceJobConfig) NewV131HistoryTableProvider() HistoryTableProvider {
	return (*V126HistoryTableProvider)(c)
}

func (c *ForeignSourceJobConfig) NewV132HistoryTableProvider() HistoryTableProvider {
	return (*V132HistoryTableProvider)(c)
}

func (c *ForeignSourceJobConfig) NewDefaultHistoryTableProvider() HistoryTableProvider {
	return (*V132HistoryTableProvider)(c)
}

// GetHistoryTable based on config file.
// Warning: Don't change it!
func (d *V126HistoryTableProvider) GetHistoryTable() string {
	cfg := (*ForeignSourceJobConfig)(d)
	return strings.Join([]string{
		HistoryTablePrefix,
		cfg.GetKafkaOutputTable(),
		d.GetHistoryTableKey(),
	}, CommonDelimiter)
}

func (d *V126HistoryTableProvider) GetHistoryTables() map[string]string {
	table := d.GetHistoryTable()
	cfg := (*ForeignSourceJobConfig)(d)
	outputQuotedTable := db.GetQuotedSchemaTable(cfg.GetKafkaOutputSchema(), cfg.GetKafkaOutputTable())
	tables := make(map[string]string)
	tables[outputQuotedTable] = table
	return tables
}

func (d *V126HistoryTableProvider) GetDeprecatedHistoryTable() string {
	cfg := (*ForeignSourceJobConfig)(d)
	return strings.Join([]string{
		DeprecatedHistoryTablePrefix,
		cfg.GetKafkaOutputTable(),
		d.GetHistoryTableKey(),
	}, CommonDelimiter)
}

// Generate history table key based on config file.
// Warning: Don't change it!
func (d *V126HistoryTableProvider) GetHistoryTableKey() string {
	config := (*ForeignSourceJobConfig)(d)
	schema := config.GetMetaSchema()
	table := config.GetKafkaOutputTable()
	return config.v126Hash(schema, table)
}

func (d *V130HistoryTableProvider) GetHistoryTable() string {
	cfg := (*ForeignSourceJobConfig)(d)
	return strings.Join([]string{
		HistoryTablePrefix,
		cfg.GetKafkaOutputTable(),
		d.GetHistoryTableKey(),
	}, CommonDelimiter)
}

func (d *V130HistoryTableProvider) GetHistoryTables() map[string]string {
	table := d.GetHistoryTable()
	cfg := (*ForeignSourceJobConfig)(d)
	outputQuotedTable := db.GetQuotedSchemaTable(cfg.GetKafkaOutputSchema(), cfg.GetKafkaOutputTable())
	tables := make(map[string]string)
	tables[outputQuotedTable] = table
	return tables
}

func (d *V130HistoryTableProvider) GetDeprecatedHistoryTable() string {
	cfg := (*ForeignSourceJobConfig)(d)
	return strings.Join([]string{
		DeprecatedHistoryTablePrefix,
		cfg.GetKafkaOutputTable(),
		d.GetHistoryTableKey(),
	}, CommonDelimiter)
}

func (d *V130HistoryTableProvider) GetHistoryTableKey() string {
	config := (*ForeignSourceJobConfig)(d)
	schema := config.GetMetaSchema()
	table := config.GetKafkaOutputTable()
	return config.v130Hash(schema, table)
}

func (d *V132HistoryTableProvider) GetHistoryTable() string {
	cfg := (*ForeignSourceJobConfig)(d)
	return strings.Join([]string{
		HistoryTablePrefix,
		cfg.GetKafkaOutputTable(),
		d.GetHistoryTableKey(),
	}, CommonDelimiter)
}

func (d *V132HistoryTableProvider) GetDeprecatedHistoryTable() string {
	cfg := (*ForeignSourceJobConfig)(d)
	return strings.Join([]string{
		DeprecatedHistoryTablePrefix,
		cfg.GetKafkaOutputTable(),
		d.GetHistoryTableKey(),
	}, CommonDelimiter)
}

// GetHistoryTables returns target table to history table map
func (d *V132HistoryTableProvider) GetHistoryTables() map[string]string {
	cfg := (*ForeignSourceJobConfig)(d)
	tables := make(map[string]string)
	outputs := cfg.GetGreenplumOutputs()
	for _, output := range outputs {
		table := strings.Join([]string{
			HistoryTablePrefix,
			output.Table,
			cfg.v132hash(output.Schema, output.Table),
		}, CommonDelimiter)
		outputQuotedTable := db.GetQuotedSchemaTable(output.Schema, output.Table)
		tables[outputQuotedTable] = table
	}
	return tables
}

func (d *V132HistoryTableProvider) GetHistoryTableKey() string {
	config := (*ForeignSourceJobConfig)(d)
	schema := config.GetKafkaOutputSchema()
	table := config.GetKafkaOutputTable()
	return config.v132hash(schema, table)
}

func validateConfigKafkaCommit(commit *ConfigKafkaCommit) error {
	if nil == commit {
		return nil
	}
	// for kafka job, MaxRow > 200?
	if commit.MaxRow < 0 || commit.Interval < 0 {
		return ErrMaxCountOrIntervalInvalid
	}
	// if both empty, then they will be set as default values.
	// default interval default 5000 ms, maxRow null
	if commit.MaxRow == 0 && commit.Interval == 0 {
		commit.Interval = defaultIntervalMS
	}

	// RecoverFailingBatch requires SaveFailingBatch
	if commit.RecoverFailingBatch && !commit.SaveFailingBatch {
		return ErrRecoverNeedFailingBatch
	}

	// 0 no idle control logic
	// positive wait for IdleDuration milliseconds before quit
	// -1 wait forever
	// other negative numbers are illegal
	if commit.IdleDuration < -1 {
		return ErrInvalidIdleDuration
	}
	consistency := strings.ToLower(commit.Consistency)
	switch consistency {
	case shared.ConsistencyStrong:
	case shared.ConsistencyAtLeast:
	case shared.ConsistencyAtMost:
	case shared.ConsistencyNone:
	case shared.ConsistencyEmpty:
	default:
		return ErrConsistencyModeInvalid
	}
	return nil
}

// Standardize converts elements in the config to the standard config items. e.g.: Make string enums to lower cases.
func (c *ForeignSourceJobConfig) Standardize() {
	output := c.GetGreenplumOutput()
	if output.Transformer != nil {
		output.Transformer.Transform = strings.TrimSpace(strings.ToLower(output.Transformer.Transform))
	}
	outputs := c.GetGreenplumOutputs()
	for _, output := range outputs {
		// set default value
		if output.Schema == "" {
			output.Schema = "public"
		}
		if output.Mode == "" {
			output.Mode = shared.ModeInsert
		} else {
			output.Mode = strings.ToLower(output.Mode)
		}

		// cast transform udf to lower case and trim
		if output.Transformer != nil {
			output.Transformer.Transform = strings.TrimSpace(strings.ToLower(output.Transformer.Transform))
		}
	}
}

// Validate validates kafka ForeignSourceJobConfig
func (c *ForeignSourceJobConfig) Validate() error {
	port := c.DBConnection.Port
	if port <= 0 || port >= 65536 {
		return errors.Errorf("Invalid config parameter 'Port'")
	}

	// CSVOption: header & newline option only used in file job
	if f, ok := c.Input.Key.(*shared.CSVSourceDataFormat); ok {
		if f.Header {
			return errors.Errorf("Invalid config parameter 'Header'")
		}

		if f.NewLine != "" {
			return errors.Errorf("Invalid config parameter 'NewLine'")
		}
	}

	// CSVOption: header & newline option only used in file job
	if f, ok := c.Input.Value.(*shared.CSVSourceDataFormat); ok {
		if f.Header {
			return errors.Errorf("Invalid config parameter 'Header'")
		}

		if f.NewLine != "" {
			return errors.Errorf("Invalid config parameter 'NewLine'")
		}
	}

	err := validateConfigKafkaCommit(&c.Commit)
	if err != nil {
		return err
	}

	err = c.Source.Validate()
	if err != nil {
		return err
	}
	outputs := c.GetGreenplumOutputs()
	for _, output := range outputs {
		err = output.Validate()
		if err != nil {
			return err
		}
	}

	cp := &c.Poll
	cp.reset(c.Commit.MaxRow, c.Commit.Interval)

	if c.Input.Transformer != nil {
		if c.Input.Transformer.Path == "" {
			return errors.Errorf("Transformer path can't be empty")
		}
	}
	return nil
}

func ParseConfig(data []byte) (cfg *ForeignSourceJobConfig, err error) {
	version := ConfigVersion{}
	if err = yaml.Unmarshal(data, &version); err != nil {
		err = util.ErrWrap(err, "Failed to parse config file")
		return
	}

	if version.Version == nil || *version.Version == "1" {
		var v1 *ConfigV1
		v1, err = ParseConfigV1(data)
		if err != nil {
			return
		}
		cfg, err = BuildConfigFromV1(v1)
		if err != nil {
			return
		}
	} else if *version.Version == "2" {
		var v2 *ConfigV2
		v2, err = ParseConfigV2(data)
		if err != nil {
			return
		}
		cfg, err = BuildConfigFromV2(v2)
		if err != nil {
			return
		}
		err = cfg.Schedule.Validate()
		if err != nil {
			return
		}
		err = cfg.Alert.Validate()
		if err != nil {
			return
		}
	} else {
		return nil, errors.Errorf("Invalid version number %s", *version.Version)
	}
	cfg.Standardize()
	err = cfg.Validate()
	if err != nil {
		return nil, err
	}
	return cfg, nil
}

// GetTopic returns topic
func (c *ForeignSourceJobConfig) GetTopic() string {
	return c.Source.Topic
}

// GetBrokers returns brokers
func (c *ForeignSourceJobConfig) GetBrokers() string {
	return c.Source.Brokers
}

// GetPartitions returns partitions
func (c *ForeignSourceJobConfig) GetPartitions() string {
	return c.Source.Partitions
}

// GetFallbackOffset returns FallbackOffset
func (c *ForeignSourceJobConfig) GetFallbackOffset() string {
	return c.Source.FallbackOffset
}

// GetProperties returns properties
func (c *ForeignSourceJobConfig) GetProperties() map[string]string {
	return c.Properties
}

// GetSaveFailingBatch returns SaveFailingBatch
func (c *ForeignSourceJobConfig) GetSaveFailingBatch() bool {
	return c.Commit.SaveFailingBatch
}

// GetRecoverFailingBatch returns RecoverFailingBatch
func (c *ForeignSourceJobConfig) GetRecoverFailingBatch() bool {
	return c.Commit.RecoverFailingBatch
}

// GetConsistency returns Consistency
func (c *ForeignSourceJobConfig) GetConsistency() string {
	return c.Commit.Consistency
}

// GetMaxCount returns MaxCount
func (c *ForeignSourceJobConfig) GetMaxCount() int {
	return int(c.Commit.MaxRow)
}

// GetIntervalMs returns Interval in ms
func (c *ForeignSourceJobConfig) GetIntervalMs() int {
	return int(c.Commit.Interval)
}

// GetIdleDurationMs returns IdleDuration in ms
func (c *ForeignSourceJobConfig) GetIdleDurationMs() int {
	return c.Commit.IdleDuration
}

// GetRunningDuration returns RunningDuration in string
func (c *ForeignSourceJobConfig) GetRunningDuration() string {
	return c.Schedule.RunningDuration
}

// GetAutoStopRestartInterval returns AutoStopRestartInterval in string
func (c *ForeignSourceJobConfig) GetAutoStopRestartInterval() string {
	return c.Schedule.AutoStopRestartInterval
}

// GetMaxRestartTimes returns MaxRestartTimes in int
func (c *ForeignSourceJobConfig) GetMaxRestartTimes() int {
	return c.Schedule.MaxRestartTimes
}

// GetQuitAtEOFAfter returns QuitAtEOFAfter in string
func (c *ForeignSourceJobConfig) GetQuitAtEOFAfter() string {
	return c.Schedule.QuitAtEOFAfter
}

// GetAlertCommand returns Command in string
func (c *ForeignSourceJobConfig) GetAlertCommand() string {
	return c.Alert.Command
}

// GetAlertWorkdir returns Workdir in string
func (c *ForeignSourceJobConfig) GetAlertWorkdir() string {
	return c.Alert.Workdir
}

// GetAlertTimeout returns Timeout in string
func (c *ForeignSourceJobConfig) GetAlertTimeout() string {
	return c.Alert.Timeout
}

// GetWindowSize returns Window size
func (c *ForeignSourceJobConfig) GetWindowSize() int {
	return int(c.Task.BatchInterval)
}

// GetWindowStatement returns Window statement
func (c *ForeignSourceJobConfig) GetWindowStatement() string {
	return c.Task.BatchSQL
}

// GetPrepareStatement returns prepare SQL statement
func (c *ForeignSourceJobConfig) GetPrepareStatement() string {
	return c.Task.PrepareSQL
}

// GetTeardownStatement returns teardown SQL statement
func (c *ForeignSourceJobConfig) GetTeardownStatement() string {
	return c.Task.TeardownSQL
}

// GetReaderPollSize returns batchsize
func (c *ForeignSourceJobConfig) GetReaderPollSize() int {
	return c.Poll.BatchSize
}

// GetTimeout returns timeot
func (c *ForeignSourceJobConfig) GetTimeout() int {
	return int(c.Poll.Timeout)
}
