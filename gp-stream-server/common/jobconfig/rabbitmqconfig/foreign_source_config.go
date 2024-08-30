package rabbitmqconfig

import (
	"crypto/md5"
	"encoding/hex"
	"strings"

	gpss "github.com/pivotal/gp-stream-server"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
	"gopkg.in/yaml.v2"
)

type RabbitJobHistoryTableProvider ForeignSourceJobConfig

var _ shared.ConfigCommonContainer = (*ForeignSourceJobConfig)(nil)

const (
	HistoryTablePrefix           = "gprabbitmq"
	DeprecatedHistoryTablePrefix = "deprecate"
	CommonDelimiter              = "_"
	defaultIntervalMS            = 5000
)

type ConfigInput struct {
	Data        shared.SourceDataFormatter
	Meta        shared.SourceDataFormatter
	Transformer *shared.ConfigTransformer
	Filter      string
	Encoding    string
	ErrorLimit  shared.ErrorLimit
	ReadBuffer  int
}

type ForeignSourceJobConfig struct {
	DBConnection shared.GreenplumConnection
	Source       ConfigRabbitmqSource
	Input        ConfigInput
	Output       *shared.ConfigGreenplumOutput
	Outputs      []*shared.ConfigGreenplumOutput
	Commit       shared.ConfigCommit
	Metadata     shared.ConfigMetadata
	Poll         shared.ConfigPoll
	Task         shared.ConfigTask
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
	panic("unsupported by foreign source rabbitmq job")
}

// GetMetadata returns metadata in config
func (c *ForeignSourceJobConfig) GetMetadata() *shared.ConfigMetadata {
	return &c.Metadata
}

// GetSchedule returns schedule in config, which is used for schedule
func (c *ForeignSourceJobConfig) GetSchedule() *shared.ConfigSchedule {
	return &c.Schedule
}

// GetAlert returns alert in config, which is used for alert
func (c *ForeignSourceJobConfig) GetAlert() *shared.ConfigAlert {
	return &c.Alert
}

// GetConfigKeyByID returns the config key by output id
func (c *ForeignSourceJobConfig) GetConfigKeyByID(id int) string {
	outputs := c.GetGreenplumOutputs()
	if id < 0 || id >= len(outputs) {
		return ""
	}
	return c.RabbitJobHash(outputs[id].Schema, outputs[id].Table)
}

// Validate check rabbitmq source partition is valid or not
func (cks *ConfigRabbitmqSource) Validate() error {
	switch cks.FallbackOffset {
	case "":
	case shared.FallbackEarliest:
	case shared.FallbackLatest:
	default:
		return shared.ErrFallbackOffsetInvalid
	}

	return nil
}

func validateConfigRabbitmqCommit(commit *shared.ConfigCommit, queue bool) error {
	if commit == nil {
		return nil
	}
	// for kafka job, MaxRow > 200?
	if commit.MaxRow < 0 || commit.Interval < 0 {
		return shared.ErrMaxCountOrIntervalInvalid
	}
	// if both empty, then they will be set as default values.
	// default interval default 5000 ms, maxRow null
	if commit.MaxRow == 0 && commit.Interval == 0 {
		commit.Interval = defaultIntervalMS
	}
	consistency := strings.ToLower(commit.Consistency)
	if consistency == shared.ConsistencyEmpty {
		gpss.Glogger.Infof("consistency not specified,use at-least as default")
		commit.Consistency = shared.ConsistencyAtLeast
		return nil
	}
	if consistency == shared.ConsistencyStrong {
		if queue {
			gpss.Glogger.Infof("consistency:strong is not supported for rabbitmq queue job")
			return shared.ErrStrongConsistencyInvalidForQueue
		} else {
			return nil
		}
	}
	if consistency != shared.ConsistencyAtLeast && consistency != shared.ConsistencyAtMost {
		return shared.ErrConsistencyModeInvalid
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
	var (
		port = c.DBConnection.Port
		err  error
	)
	if port <= 0 || port >= 65536 {
		return errors.Errorf("Invalid config parameter 'Port'")
	}

	// CSVOption: header & newline option only used in file job
	if f, ok := c.Input.Data.(*shared.CSVSourceDataFormat); ok {
		if f.Header {
			return errors.Errorf("Invalid config parameter 'Header'")
		}
		if f.NewLine != "" {
			return errors.Errorf("Invalid config parameter 'NewLine'")
		}
	}

	if err = validateConfigRabbitmqCommit(&c.Commit, c.Source.Queue != ""); err != nil {
		return err
	}
	if err = c.Source.Validate(); err != nil {
		return err
	}
	outputs := c.GetGreenplumOutputs()
	for _, output := range outputs {
		if err = output.Validate(); err != nil {
			return err
		}
	}

	cp := &c.Poll
	cp.Reset(c.Commit.MaxRow, c.Commit.Interval)

	if t := c.Input.Transformer; t != nil {
		if t.Path == "" {
			return errors.Errorf("Transformer path can't be empty")
		}
	}
	return nil
}

func ParseConfig(data []byte) (cfg *ForeignSourceJobConfig, err error) {
	version := shared.ConfigVersion{}
	if err = yaml.Unmarshal(data, &version); err != nil {
		err = util.ErrWrap(err, "Failed to parse config file")
		return
	}
	if *version.Version == "2" {
		var v2 *ConfigV2
		if v2, err = ParseConfigV2(data); err != nil {
			return
		}
		if cfg, err = BuildConfigFromV2(v2); err != nil {
			return
		}
		if err = cfg.Schedule.Validate(); err != nil {
			return
		}
		if err = cfg.Alert.Validate(); err != nil {
			return
		}
	} else {
		return nil, errors.Errorf("Invalid version number %s", *version.Version)
	}
	cfg.Standardize()
	if err = cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// GetConfigKey returns a hash value, which is used as jobID and uniqueKey
func (c *ForeignSourceJobConfig) GetConfigKey() string {
	if c.Output != nil {
		schema := c.GetRabbitmqOutputSchema()
		table := c.GetRabbitmqOutputTable()
		return c.RabbitJobHash(schema, table)
	}
	// for multiple outputs, the config key includes hash of all outputs
	if c.Outputs != nil {
		hasher := md5.New()
		_, _ = hasher.Write([]byte(c.DBConnection.Database))
		for _, output := range c.Outputs {
			_, _ = hasher.Write([]byte(output.Schema))
			_, _ = hasher.Write([]byte(output.Table))
		}
		if c.Source.SuperStream != "" {
			_, _ = hasher.Write([]byte(c.Source.SuperStream))
		}
		if c.Source.Stream != "" {
			_, _ = hasher.Write([]byte(c.Source.Stream))
		}
		if c.Source.Queue != "" {
			_, _ = hasher.Write([]byte(c.Source.Queue))
		}
		result := hasher.Sum(nil)
		return hex.EncodeToString(result)
	}
	return ""
}

// JobId and TableKey's hash algorithm
func (c *ForeignSourceJobConfig) RabbitJobHash(schema, table string) string {
	hasher := md5.New()
	//default write sequence is dictionary order way with config field names
	_, _ = hasher.Write([]byte(c.DBConnection.Database))
	_, _ = hasher.Write([]byte(schema))
	_, _ = hasher.Write([]byte(table))
	if c.Source.SuperStream != "" {
		_, _ = hasher.Write([]byte(c.Source.SuperStream))
	}
	if c.Source.Stream != "" {
		_, _ = hasher.Write([]byte(c.Source.Stream))
	}
	if c.Source.Queue != "" {
		_, _ = hasher.Write([]byte(c.Source.Queue))
	}
	_, _ = hasher.Write([]byte(c.Source.VirtualHost))
	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}

// GetRabbitmqOutputSchema returns output schema in config
func (c *ForeignSourceJobConfig) GetRabbitmqOutputSchema() string {
	return c.GetGreenplumOutput().Schema
}

// GetRabbitmqOutputTable returns output table in config
func (c *ForeignSourceJobConfig) GetRabbitmqOutputTable() string {
	return c.GetGreenplumOutput().Table
}

// GetRabbitmqOutputTables returns all target tables in config
func (c *ForeignSourceJobConfig) GetRabbitmqOutputTables() []string {
	tables := make([]string, 0)
	outputs := c.GetGreenplumOutputs()
	for _, output := range outputs {
		tables = append(tables, output.Table)
	}
	return tables
}

// GetConfigKeys returns all config keys of each output.
// It is used for history table hash
func (c *ForeignSourceJobConfig) GetConfigKeys() []string {
	keys := make([]string, 0)
	outputs := c.GetGreenplumOutputs()
	for _, output := range outputs {
		keys = append(keys, c.RabbitJobHash(output.Schema, output.Table))
	}
	return keys
}

// GetErrLimit returns  error limit string
func (c *ForeignSourceJobConfig) GetErrLimit() string {
	return c.Input.ErrorLimit.String()
}

// GetEncoding returns  error limit string
func (c *ForeignSourceJobConfig) GetEncoding() string {
	return c.Input.Encoding
}

// GetSuperStream returns source super stream
func (c *ForeignSourceJobConfig) GetSuperStream() string {
	return c.Source.SuperStream
}

// GetStream returns source stream
func (c *ForeignSourceJobConfig) GetStream() string {
	return c.Source.Stream
}

// GetQueue returns source queue
func (c *ForeignSourceJobConfig) GetQueue() string {
	return c.Source.Queue
}

// GetServer returns  error limit string
func (c *ForeignSourceJobConfig) GetServer() string {
	return c.Source.Server
}

// GetMaxCount returns MaxCount
func (c *ForeignSourceJobConfig) GetMaxCount() int {
	return int(c.Commit.MaxRow)
}

// GetIntervalMs returns Interval in ms
func (c *ForeignSourceJobConfig) GetIntervalMs() int {
	return int(c.Commit.Interval)
}

// GetVirtualHost returns virtual host
func (c *ForeignSourceJobConfig) GetVirtualHost() string {
	return c.Source.VirtualHost
}

func (c *ForeignSourceJobConfig) NewV132HistoryTableProvider() shared.HistoryTableProvider {
	return (*RabbitJobHistoryTableProvider)(c)
}

func (c *ForeignSourceJobConfig) NewDefaultHistoryTableProvider() shared.HistoryTableProvider {
	return (*RabbitJobHistoryTableProvider)(c)
}

func (c *ForeignSourceJobConfig) GetMetaSchema() string {
	return c.Metadata.Schema
}

func (RHP *RabbitJobHistoryTableProvider) GetHistoryTable() string {
	cfg := (*ForeignSourceJobConfig)(RHP)
	res := strings.Join([]string{
		HistoryTablePrefix,
		cfg.GetRabbitmqOutputTable(),
		RHP.GetHistoryTableKey(),
	}, CommonDelimiter)

	return res
}

func (RHP *RabbitJobHistoryTableProvider) GetHistoryTableKey() string {
	config := (*ForeignSourceJobConfig)(RHP)
	schema := config.GetRabbitmqOutputSchema()
	table := config.GetRabbitmqOutputTable()
	return config.RabbitJobHash(schema, table)
}

func (RHP *RabbitJobHistoryTableProvider) GetDeprecatedHistoryTable() string {
	cfg := (*ForeignSourceJobConfig)(RHP)
	res := strings.Join([]string{
		DeprecatedHistoryTablePrefix,
		cfg.GetRabbitmqOutputTable(),
		RHP.GetHistoryTableKey(),
	}, CommonDelimiter)

	return res
}

func (RHP *RabbitJobHistoryTableProvider) GetHistoryTables() map[string]string {
	cfg := (*ForeignSourceJobConfig)(RHP)
	tables := make(map[string]string)
	outputs := cfg.GetGreenplumOutputs()
	for _, output := range outputs {
		table := strings.Join([]string{
			HistoryTablePrefix,
			output.Table,
			cfg.RabbitJobHash(output.Schema, output.Table),
		}, CommonDelimiter)
		outputQuotedTable := db.GetQuotedSchemaTable(output.Schema, output.Table)
		tables[outputQuotedTable] = table
	}
	return tables
}
